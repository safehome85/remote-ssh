package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"remote-ssh-client/internal/hub"
)

func main() {
	addr := os.Getenv("HUB_LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8098"
	}

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "serve":
		token := os.Getenv("HUB_ENROLL_TOKEN")
		if token == "" {
			log.Fatal("HUB_ENROLL_TOKEN is required")
		}
		srv := hub.NewServerWithConfig(hub.Config{
			EnrollToken:   token,
			AdminUser:     os.Getenv("HUB_ADMIN_USER"),
			AdminPass:     os.Getenv("HUB_ADMIN_PASS"),
			AgentFilePath:    os.Getenv("HUB_AGENT_PATH"),
			InstallZipPath:   os.Getenv("HUB_INSTALL_ZIP"),
			InstallCmdPath:   os.Getenv("HUB_INSTALL_CMD"),
			OpenSSHZipPath:   os.Getenv("HUB_OPENSSH_ZIP"),
			AgentVersion:     os.Getenv("HUB_AGENT_VERSION"),
			AuthLogPath:      os.Getenv("HUB_AUTH_LOG"),
			StatePath:        os.Getenv("HUB_STATE_PATH"),
			SnippetsPath:     os.Getenv("HUB_SNIPPETS_PATH"),
			WebSSHKeyPath:    os.Getenv("HUB_WEB_SSH_KEY"),
			TelegramBotToken: os.Getenv("TELEGRAM_BOT_TOKEN"),
			TelegramChatID:   os.Getenv("TELEGRAM_CHAT_ID"),
		})
		if wsAddr := os.Getenv("HUB_WS_ADDR"); wsAddr != "" && wsAddr != addr {
			go func() {
				log.Printf("support-hub public/ws listener on %s", wsAddr)
				if err := http.ListenAndServe(wsAddr, srv.ServePublic()); err != nil {
					log.Fatalf("ws server error: %v", err)
				}
			}()
		}
		log.Printf("support-hub listening on %s", addr)
		if err := http.ListenAndServe(addr, srv); err != nil {
			log.Fatalf("server error: %v", err)
		}

	case "list":
		resp, err := (&http.Client{Timeout: 5 * time.Second}).Get(fmt.Sprintf("http://%s/clients?format=text", addr))
		if err != nil {
			fmt.Fprintf(os.Stderr, "failed to reach support-hub at %s: %v\n", addr, err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		_, _ = io.Copy(os.Stdout, resp.Body)

	case "connect":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: support-hub connect <target>")
			os.Exit(1)
		}
		if err := bridgeConnect(addr, os.Args[2]); err != nil {
			fmt.Fprintf(os.Stderr, "connect error: %v\n", err)
			os.Exit(1)
		}

	case "ssh-bridge":
		if err := runSSHBridge(addr); err != nil {
			fmt.Fprintf(os.Stderr, "ssh-bridge error: %v\n", err)
			os.Exit(1)
		}

	default:
		printUsage()
		os.Exit(1)
	}
}

func bridgeConnect(addr, target string) error {
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	defer conn.Close()

	req := fmt.Sprintf("GET /connect?target=%s HTTP/1.1\r\nHost: %s\r\n\r\n", url.QueryEscape(target), addr)
	if _, err := conn.Write([]byte(req)); err != nil {
		return fmt.Errorf("write request: %w", err)
	}

	br := bufio.NewReader(conn)
	statusLine, err := br.ReadString('\n')
	if err != nil {
		return fmt.Errorf("read status: %w", err)
	}
	if !strings.Contains(statusLine, "200") {
		body, _ := io.ReadAll(br)
		return fmt.Errorf("%s %s", strings.TrimSpace(statusLine), strings.TrimSpace(string(body)))
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return fmt.Errorf("read headers: %w", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}

	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(os.Stdout, br)
		done <- struct{}{}
	}()
	<-done
	return nil
}

func runSSHBridge(addr string) error {
	orig := strings.Fields(os.Getenv("SSH_ORIGINAL_COMMAND"))
	if len(orig) < 4 {
		return fmt.Errorf("invalid SSH_ORIGINAL_COMMAND")
	}
	id, hostname := orig[0], orig[1]
	username := strings.Join(orig[2:len(orig)-1], " ")
	portStr := orig[len(orig)-1]
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 {
		return fmt.Errorf("invalid port: %s", portStr)
	}
	remoteIP := ""
	if connFields := strings.Fields(os.Getenv("SSH_CONNECTION")); len(connFields) > 0 {
		remoteIP = connFields[0]
	}

	regBody, _ := json.Marshal(map[string]any{
		"id":         id,
		"hostname":   hostname,
		"username":   username,
		"remote_ip":  remoteIP,
		"local_port": port,
	})
	// Allow brief delay on initial connect for OpenSSH remote forward bind, then verify registration.
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		resp, err := (&http.Client{Timeout: 6 * time.Second}).Post("http://"+addr+"/internal/ssh-register", "application/json", bytes.NewReader(regBody))
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 300 {
				lastErr = nil
				break
			}
			lastErr = fmt.Errorf("register status %d", resp.StatusCode)
		} else {
			lastErr = err
		}
		time.Sleep(500 * time.Millisecond)
	}
	if lastErr != nil {
		return lastErr
	}

	defer func() {
		unregBody, _ := json.Marshal(map[string]any{"id": id, "local_port": port})
		if r, err := (&http.Client{Timeout: 3 * time.Second}).Post("http://"+addr+"/internal/ssh-unregister", "application/json", bytes.NewReader(unregBody)); err == nil {
			_ = r.Body.Close()
		}
	}()

	// Heartbeat every 20s so hub restarts automatically re-register active OpenSSH tunnels.
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(done)
	}()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return nil
		case <-ticker.C:
			if r, err := (&http.Client{Timeout: 6 * time.Second}).Post("http://"+addr+"/internal/ssh-register", "application/json", bytes.NewReader(regBody)); err == nil {
				sc := r.StatusCode
				_ = r.Body.Close()
				if sc == http.StatusBadGateway {
					return fmt.Errorf("tunnel ssh banner dead, restarting")
				}
			}
		}
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: support-hub <serve|list|connect <target>>")
}
