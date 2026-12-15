package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"remote-ssh-client/internal/installer"
	"remote-ssh-client/internal/protocol"
	"remote-ssh-client/internal/sshd"
	"remote-ssh-client/internal/telemetry"
	"remote-ssh-client/internal/updater"
)

// Build-time configuration injected via -ldflags.
var (
	HubURL        = ""
	EnrollToken   = ""
	AuthorizedKey = ""
	AgentVersion  = "1.3.0"
)

func main() {
	handled, dataDir := installer.RunOrInstall(func(ctx context.Context) {
		runAgent(ctx, installDataDir(), true)
	})
	if handled {
		return
	}
	runAgent(context.Background(), dataDir, false)
}

func installDataDir() string {
	if pd := os.Getenv("ProgramData"); pd != "" {
		dir := filepath.Join(pd, "SupportAgent")
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
	}
	if la := os.Getenv("LocalAppData"); la != "" {
		return filepath.Join(la, "SupportAgent")
	}
	return os.TempDir()
}

func runAgent(ctx context.Context, dataDir string, isService bool) {
	_ = os.MkdirAll(dataDir, 0o755)
	if exe, err := os.Executable(); err == nil {
		_ = os.Remove(exe + ".old")
	}
	if f, err := os.OpenFile(filepath.Join(dataDir, "agent.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		log.SetOutput(f)
		defer f.Close()
	}

	if HubURL == "" || EnrollToken == "" || AuthorizedKey == "" {
		log.Fatal("agent build configuration is incomplete")
	}

	sshSrv, err := sshd.NewServer(AuthorizedKey, dataDir)
	if err != nil {
		log.Fatalf("init sshd: %v", err)
	}

	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "win-client"
	}
	username := currentUsername()
	clientID := stableClientID(hostname, username, dataDir)
	baseURL := updater.BaseURLFromWS(HubURL)

	go runTelemetryLoop(ctx, baseURL, clientID)
	go runUpdaterLoop(ctx, baseURL, isService)

	backoff := 2 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		startedAt := time.Now()
		err := connectAndServe(ctx, sshSrv, clientID, hostname, username)
		if time.Since(startedAt) > 10*time.Second {
			backoff = 2 * time.Second
		}
		if err != nil {
			log.Printf("tunnel disconnected: %v (retrying in %s)", err, backoff)
		}

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}
}

func runTelemetryLoop(ctx context.Context, baseURL, clientID string) {
	var speedBits uint64 // math.Float64bits stored atomically as uint64*100

	measureSpeed := func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/speedtest", nil)
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+EnrollToken)
		start := time.Now()
		resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
		if err != nil {
			return
		}
		n, _ := io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		elapsed := time.Since(start).Seconds()
		if elapsed > 0 && n > 0 {
			mbps := (float64(n) * 8.0) / (elapsed * 1_000_000.0)
			atomic.StoreUint64(&speedBits, uint64(mbps*100))
		}
	}

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(8 * time.Second):
			measureSpeed()
		}
		st := time.NewTicker(15 * time.Minute)
		defer st.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-st.C:
				measureSpeed()
			}
		}
	}()

	send := func() {
		snap := telemetry.Collect(AgentVersion)
		snap.SpeedMbps = float64(atomic.LoadUint64(&speedBits)) / 100.0
		body, _ := json.Marshal(snap)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/telemetry", bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+EnrollToken)
		req.Header.Set("X-Client-ID", clientID)
		req.Header.Set("Content-Type", "application/json")
		resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}

	select {
	case <-ctx.Done():
		return
	case <-time.After(3 * time.Second):
		send()
	}

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			send()
		}
	}
}

func runUpdaterLoop(ctx context.Context, baseURL string, isService bool) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(15 * time.Second):
		if updater.CheckAndApply(baseURL) {
			updater.RestartSelf(isService)
		}
	}

	ticker := time.NewTicker(30 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if updater.CheckAndApply(baseURL) {
				updater.RestartSelf(isService)
			}
		}
	}
}

func connectAndServe(ctx context.Context, sshSrv *sshd.Server, clientID, hostname, username string) error {
	headers := http.Header{
		"Authorization": []string{"Bearer " + EnrollToken},
		"X-Client-ID":   []string{clientID},
		"X-Hostname":    []string{hostname},
		"X-Username":    []string{username},
		"X-Arch":        []string{runtime.GOARCH},
	}

	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second}
	ws, resp, err := dialer.DialContext(ctx, HubURL, headers)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusForbidden {
			log.Printf("client blocked by hub")
			time.Sleep(5 * time.Minute)
		}
		return err
	}
	defer ws.Close()

	cfg := yamux.DefaultConfig()
	cfg.KeepAliveInterval = 20 * time.Second
	cfg.ConnectionWriteTimeout = 10 * time.Second
	cfg.EnableKeepAlive = true

	sess, err := yamux.Server(protocol.NewWSConn(ws), cfg)
	if err != nil {
		return err
	}
	defer sess.Close()

	log.Printf("connected to hub %s as %s (%s)", HubURL, hostname, clientID)

	go func() {
		<-ctx.Done()
		_ = sess.Close()
	}()

	for {
		stream, err := sess.Accept()
		if err != nil {
			return err
		}
		go sshSrv.HandleConn(stream)
	}
}

func currentUsername() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return strings.TrimSpace(u.Username)
	}
	if u := os.Getenv("USERNAME"); u != "" {
		return u
	}
	return "User"
}

func stableClientID(hostname, username, dataDir string) string {
	idPath := filepath.Join(dataDir, "client_id")
	if raw, err := os.ReadFile(idPath); err == nil && len(raw) > 0 {
		return string(raw)
	}
	sum := sha256.Sum256([]byte(hostname + "|" + username + "|" + time.Now().Format(time.RFC3339Nano)))
	id := hex.EncodeToString(sum[:8])
	_ = os.WriteFile(idPath, []byte(id), 0o600)
	return id
}
