package hub

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/crypto/ssh"
)

func (s *Server) dialClientStream(targetOrID string) (net.Conn, ClientInfo, error) {
	sess, localPort, info, ok := s.registry.LookupTarget(targetOrID)
	if !ok {
		return nil, ClientInfo{}, fmt.Errorf("client %q is offline", targetOrID)
	}
	if sess != nil {
		stream, err := sess.Open()
		return stream, info, err
	}
	if info.Platform == "mikrotik" && info.SSHHost != "" {
		port := info.SSHPort
		if port <= 0 {
			port = 22
		}
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", info.SSHHost, port), 5*time.Second)
		return conn, info, err
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", localPort), 5*time.Second)
	return conn, info, err
}

func sshUserForClient(info ClientInfo) string {
	u := strings.TrimSpace(info.Username)
	if info.Platform == "mikrotik" {
		if u == "" {
			return "support"
		}
		return u
	}
	if idx := strings.LastIndex(u, `\`); idx >= 0 {
		u = u[idx+1:]
	}
	u = strings.TrimSuffix(u, "$")
	if u == "" || strings.EqualFold(u, info.Hostname) {
		return "User"
	}
	return u
}

func (s *Server) dialClientSSH(targetOrID string) (*ssh.Client, ClientInfo, error) {
	if s.cfg.WebSSHKeyPath == "" {
		return nil, ClientInfo{}, fmt.Errorf("HUB_WEB_SSH_KEY is not configured")
	}
	rawKey, err := os.ReadFile(s.cfg.WebSSHKeyPath)
	if err != nil {
		return nil, ClientInfo{}, fmt.Errorf("read web ssh key: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(rawKey)
	if err != nil {
		return nil, ClientInfo{}, fmt.Errorf("parse web ssh key: %w", err)
	}

	_, _, info, ok := s.registry.LookupTarget(targetOrID)
	if !ok {
		return nil, ClientInfo{}, fmt.Errorf("client %q is offline", targetOrID)
	}
	candidates := []string{sshUserForClient(info)}
	fallbacks := []string{"Администратор", "Administrator", "User"}
	if info.Platform == "mikrotik" {
		fallbacks = []string{"support", "admin"}
	}
	for _, fb := range fallbacks {
		if fb != candidates[0] {
			candidates = append(candidates, fb)
		}
	}

	var lastErr error
	for _, u := range candidates {
		stream, _, err := s.dialClientStream(targetOrID)
		if err != nil {
			return nil, info, err
		}
		_ = stream.SetDeadline(time.Now().Add(6 * time.Second))
		sshConn, chans, reqs, err := ssh.NewClientConn(stream, info.Name, &ssh.ClientConfig{
			User:            u,
			Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			Timeout:         6 * time.Second,
		})
		if err == nil {
			_ = stream.SetDeadline(time.Time{})
			return ssh.NewClient(sshConn, chans, reqs), info, nil
		}
		_ = stream.Close()
		lastErr = err
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return nil, info, fmt.Errorf("SSH-туннель клиента %s не отвечает (таймаут 6с)", info.Name)
		}
	}
	return nil, info, fmt.Errorf("ssh auth: %w", lastErr)
}

func (s *Server) execClientPS(targetOrID, script string) (string, ClientInfo, error) {
	client, info, err := s.dialClientSSH(targetOrID)
	if err != nil {
		return "", info, err
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return "", info, err
	}
	defer sess.Close()

	// Wrap script to emit pure ASCII Base64 of UTF-8 bytes.
	wrapped := "$ProgressPreference = 'SilentlyContinue'; $__r = (& { " + script + " } 2>&1 | Out-String).Trim(); [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($__r))"
	var outBuf, errBuf bytes.Buffer
	sess.Stdout = &outBuf
	sess.Stderr = &errBuf
	timer := time.AfterFunc(30*time.Second, func() {
		_ = sess.Close()
		_ = client.Close()
	})
	defer timer.Stop()

	encWrapped := encodeUTF16LEBase64(wrapped)
	if len(encWrapped) > 7000 {
		var zbuf bytes.Buffer
		if fw, ferr := flate.NewWriter(&zbuf, flate.BestCompression); ferr == nil {
			_, _ = fw.Write([]byte(wrapped))
			_ = fw.Close()
			zB64 := base64.StdEncoding.EncodeToString(zbuf.Bytes())
			decomp := `$ms=New-Object IO.MemoryStream(,[Convert]::FromBase64String('` + zB64 + `'));$ds=New-Object IO.Compression.DeflateStream($ms,[IO.Compression.CompressionMode]::Decompress);$sr=New-Object IO.StreamReader($ds,[Text.Encoding]::UTF8);Invoke-Expression ($sr.ReadToEnd())`
			encWrapped = encodeUTF16LEBase64(decomp)
		}
	}
	if len(encWrapped) <= 7500 {
		err = sess.Run("powershell.exe -NoProfile -NonInteractive -InputFormat None -EncodedCommand " + encWrapped)
	} else {
		inB64 := base64.StdEncoding.EncodeToString([]byte(wrapped)) + "\n"
		sess.Stdin = strings.NewReader(inB64)
		psLoader := `$__b=[Console]::In.ReadLine(); Invoke-Expression ([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($__b)))`
		err = sess.Run("powershell.exe -NoProfile -NonInteractive -EncodedCommand " + encodeUTF16LEBase64(psLoader))
	}
	combined := strings.TrimSpace(outBuf.String())
	if decoded, decErr := base64.StdEncoding.DecodeString(combined); decErr == nil && len(decoded) > 0 {
		combined = strings.TrimSpace(string(decoded))
	}
	if err != nil {
		if errStr := strings.TrimSpace(errBuf.String()); errStr != "" {
			if combined != "" {
				combined += "\n" + errStr
			} else {
				combined = errStr
			}
		}
	}
	return combined, info, err
}

func encodeUTF16LEBase64(s string) string {
	u := utf16.Encode([]rune(s))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}
