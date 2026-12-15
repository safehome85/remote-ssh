package sshd

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Server handles incoming SSH connections over multiplexed tunnel streams.
type Server struct {
	config *ssh.ServerConfig
}

// NewServer creates an SSH server that accepts any of the given OpenSSH public keys.
func NewServer(authorizedKeysData, hostKeyDir string) (*Server, error) {
	var allowedKeys []ssh.PublicKey
	normalized := strings.ReplaceAll(authorizedKeysData, `\n`, "\n")
	rest := []byte(normalized)
	for len(bytes.TrimSpace(rest)) > 0 {
		pubKey, _, _, next, err := ssh.ParseAuthorizedKey(rest)
		if err != nil {
			return nil, fmt.Errorf("parse authorized key: %w", err)
		}
		allowedKeys = append(allowedKeys, pubKey)
		rest = next
	}
	if len(allowedKeys) == 0 {
		return nil, fmt.Errorf("no authorized keys provided")
	}

	signer, err := loadOrCreateHostKey(hostKeyDir)
	if err != nil {
		return nil, fmt.Errorf("host key: %w", err)
	}

	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			marshaled := key.Marshal()
			for _, allowed := range allowedKeys {
				if bytes.Equal(marshaled, allowed.Marshal()) {
					return &ssh.Permissions{
						Extensions: map[string]string{"pubkey-fp": ssh.FingerprintSHA256(key)},
					}, nil
				}
			}
			return nil, fmt.Errorf("unknown public key for %s", conn.User())
		},
	}
	cfg.AddHostKey(signer)

	return &Server{config: cfg}, nil
}

// HandleConn performs the SSH handshake on conn and serves channels until closed.
func (s *Server) HandleConn(conn net.Conn) {
	defer conn.Close()

	sshConn, chans, reqs, err := ssh.NewServerConn(conn, s.config)
	if err != nil {
		log.Printf("ssh handshake failed: %v", err)
		return
	}
	defer sshConn.Close()

	go ssh.DiscardRequests(reqs)

	for newChannel := range chans {
		switch newChannel.ChannelType() {
		case "session":
			go s.handleSession(newChannel)
		case "direct-tcpip":
			go s.handleDirectTCPIP(newChannel)
		default:
			_ = newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
		}
	}
}

func (s *Server) handleSession(newChannel ssh.NewChannel) {
	ch, requests, err := newChannel.Accept()
	if err != nil {
		return
	}

	var mu sync.Mutex
	cols, rows := 120, 30
	hasPTY := false
	var resizeFn func(w, h int)

	for req := range requests {
		switch req.Type {
		case "pty-req":
			if len(req.Payload) >= 4 {
				termLen := binary.BigEndian.Uint32(req.Payload[:4])
				off := 4 + int(termLen)
				if len(req.Payload) >= off+8 {
					w := int(binary.BigEndian.Uint32(req.Payload[off : off+4]))
					h := int(binary.BigEndian.Uint32(req.Payload[off+4 : off+8]))
					if w > 0 && h > 0 {
						cols, rows = w, h
					}
				}
			}
			hasPTY = true
			if req.WantReply {
				_ = req.Reply(true, nil)
			}

		case "window-change":
			if len(req.Payload) >= 8 {
				w := int(binary.BigEndian.Uint32(req.Payload[:4]))
				h := int(binary.BigEndian.Uint32(req.Payload[4:8]))
				mu.Lock()
				cols, rows = w, h
				fn := resizeFn
				mu.Unlock()
				if fn != nil && w > 0 && h > 0 {
					fn(w, h)
				}
			}
			if req.WantReply {
				_ = req.Reply(true, nil)
			}

		case "env":
			if req.WantReply {
				_ = req.Reply(true, nil)
			}

		case "shell":
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
			go func() {
				defer ch.Close()
				mu.Lock()
				w, h, pty := cols, rows, hasPTY
				mu.Unlock()
				code := runShell(ch, w, h, pty, func(fn func(int, int)) {
					mu.Lock()
					resizeFn = fn
					mu.Unlock()
				})
				sendExitStatus(ch, code)
			}()
			return

		case "exec":
			var payload struct{ Command string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil {
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
				_ = ch.Close()
				return
			}
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
			go func() {
				defer ch.Close()
				code := runExec(ch, payload.Command)
				sendExitStatus(ch, code)
			}()
			return

		case "subsystem":
			var payload struct{ Name string }
			if err := ssh.Unmarshal(req.Payload, &payload); err != nil || payload.Name != "sftp" {
				if req.WantReply {
					_ = req.Reply(false, nil)
				}
				continue
			}
			if req.WantReply {
				_ = req.Reply(true, nil)
			}
			go func() {
				defer ch.Close()
				srv, err := sftp.NewServer(ch)
				if err != nil {
					return
				}
				_ = srv.Serve()
				_ = srv.Close()
			}()
			return

		default:
			if req.WantReply {
				_ = req.Reply(false, nil)
			}
		}
	}
}

func (s *Server) handleDirectTCPIP(newChannel ssh.NewChannel) {
	var msg struct {
		DestAddr   string
		DestPort   uint32
		OriginAddr string
		OriginPort uint32
	}
	if err := ssh.Unmarshal(newChannel.ExtraData(), &msg); err != nil {
		_ = newChannel.Reject(ssh.ConnectionFailed, "invalid direct-tcpip payload")
		return
	}

	target := net.JoinHostPort(msg.DestAddr, fmt.Sprintf("%d", msg.DestPort))
	remote, err := net.Dial("tcp", target)
	if err != nil {
		_ = newChannel.Reject(ssh.ConnectionFailed, err.Error())
		return
	}

	ch, reqs, err := newChannel.Accept()
	if err != nil {
		_ = remote.Close()
		return
	}
	go ssh.DiscardRequests(reqs)

	go func() {
		defer ch.Close()
		defer remote.Close()
		done := make(chan struct{}, 2)
		go func() {
			_, _ = io.Copy(remote, ch)
			done <- struct{}{}
		}()
		go func() {
			_, _ = io.Copy(ch, remote)
			done <- struct{}{}
		}()
		<-done
	}()
}

func runCmdWithChannel(cmd *exec.Cmd, ch ssh.Channel) int {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return 1
	}
	cmd.Stdout = ch
	cmd.Stderr = ch.Stderr()
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return 1
	}
	go func() {
		_, _ = io.Copy(stdin, ch)
		_ = stdin.Close()
	}()
	if err := cmd.Wait(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		return 1
	}
	return 0
}

func sendExitStatus(ch ssh.Channel, code int) {
	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, uint32(code))
	_, _ = ch.SendRequest("exit-status", false, payload)
}

func loadOrCreateHostKey(dir string) (ssh.Signer, error) {
	if dir != "" {
		keyPath := filepath.Join(dir, "host_ed25519")
		if raw, err := os.ReadFile(keyPath); err == nil {
			if signer, err := ssh.ParsePrivateKey(raw); err == nil {
				return signer, nil
			}
		}
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		block, err := ssh.MarshalPrivateKey(priv, "")
		if err != nil {
			return nil, err
		}
		pemBytes := pem.EncodeToMemory(block)
		_ = os.MkdirAll(dir, 0o700)
		_ = os.WriteFile(keyPath, pemBytes, 0o600)
		return ssh.NewSignerFromKey(priv)
	}

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(priv)
}
