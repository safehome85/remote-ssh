package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

type webTermInit struct {
	Target     string `json:"target"`
	PrivateKey string `json:"privateKey"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}

type webTermMsg struct {
	Type string `json:"type"`
	Data string `json:"data,omitempty"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
}

func (s *Server) handleWebSSH(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()

	_, rawInit, err := ws.ReadMessage()
	if err != nil {
		return
	}
	var init webTermInit
	if err := json.Unmarshal(rawInit, &init); err != nil || init.Target == "" {
		_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\n[error: target is required]\r\n"))
		return
	}
	if init.Cols <= 0 {
		init.Cols = 120
	}
	if init.Rows <= 0 {
		init.Rows = 30
	}

	keyBytes := []byte(init.PrivateKey)
	if len(keyBytes) == 0 && s.cfg.WebSSHKeyPath != "" {
		rawKey, err := os.ReadFile(s.cfg.WebSSHKeyPath)
		if err != nil {
			_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("\r\n[failed to read server web ssh key: %v]\r\n", err)))
			return
		}
		keyBytes = rawKey
	}
	if len(keyBytes) == 0 {
		_ = ws.WriteMessage(websocket.TextMessage, []byte("\r\n[error: private key is required]\r\n"))
		return
	}

	signer, err := ssh.ParsePrivateKey(keyBytes)
	if err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("\r\n[invalid private key: %v]\r\n", err)))
		return
	}

	stream, info, err := s.dialClientStream(init.Target)
	if err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("\r\n[tunnel open error: %v]\r\n", err)))
		return
	}
	defer stream.Close()

	sshConn, chans, reqs, err := ssh.NewClientConn(stream, info.Name, &ssh.ClientConfig{
		User:            sshUserForClient(info),
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("\r\n[ssh auth failed: %v]\r\n", err)))
		return
	}
	client := ssh.NewClient(sshConn, chans, reqs)
	defer client.Close()

	sshSess, err := client.NewSession()
	if err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("\r\n[session error: %v]\r\n", err)))
		return
	}
	defer sshSess.Close()

	if err := sshSess.RequestPty("xterm-256color", init.Rows, init.Cols, ssh.TerminalModes{}); err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("\r\n[pty error: %v]\r\n", err)))
		return
	}

	stdin, err := sshSess.StdinPipe()
	if err != nil {
		return
	}
	stdout, err := sshSess.StdoutPipe()
	if err != nil {
		return
	}
	stderr, err := sshSess.StderrPipe()
	if err != nil {
		return
	}

	if err := sshSess.Shell(); err != nil {
		_ = ws.WriteMessage(websocket.TextMessage, []byte(fmt.Sprintf("\r\n[shell error: %v]\r\n", err)))
		return
	}

	s.registry.AddAudit("WEB_TERM", info.Name, clientIP(r), "opened")

	var wsMu sync.Mutex
	sendText := func(b []byte) {
		wsMu.Lock()
		defer wsMu.Unlock()
		_ = ws.WriteMessage(websocket.TextMessage, b)
	}

	pipeOut := func(rd io.Reader) {
		buf := make([]byte, 4096)
		for {
			n, err := rd.Read(buf)
			if n > 0 {
				sendText(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}
	go pipeOut(stdout)
	go pipeOut(stderr)

	go func() {
		for {
			_, msgBytes, err := ws.ReadMessage()
			if err != nil {
				_ = stdin.Close()
				_ = sshSess.Close()
				return
			}
			var msg webTermMsg
			if err := json.Unmarshal(msgBytes, &msg); err == nil && msg.Type != "" {
				switch msg.Type {
				case "input":
					_, _ = io.WriteString(stdin, msg.Data)
				case "resize":
					if msg.Cols > 0 && msg.Rows > 0 {
						_ = sshSess.WindowChange(msg.Rows, msg.Cols)
					}
				}
			} else {
				_, _ = stdin.Write(msgBytes)
			}
		}
	}()

	_ = sshSess.Wait()
}
