package hub

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"remote-ssh-client/internal/protocol"
)

func TestHubAuthAndConnect(t *testing.T) {
	srv := httptest.NewServer(NewServer("secret-token"))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	// 1. Unauthorized request must fail with 401.
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, http.Header{
		"Authorization": []string{"Bearer wrong"},
		"X-Client-ID":   []string{"id-1"},
	})
	if err == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got err=%v resp=%v", err, resp)
	}

	// 2. Authorized Windows mock client connects.
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{
		"Authorization": []string{"Bearer secret-token"},
		"X-Client-ID":   []string{"id-1"},
		"X-Hostname":    []string{"DESKTOP-4DOACTB"},
		"X-Username":    []string{"User"},
	})
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer ws.Close()

	agentSess, err := yamux.Server(protocol.NewWSConn(ws), nil)
	if err != nil {
		t.Fatalf("yamux server failed: %v", err)
	}
	defer agentSess.Close()

	go func() {
		stream, err := agentSess.Accept()
		if err != nil {
			return
		}
		defer stream.Close()
		_, _ = io.Copy(stream, stream)
	}()

	// Wait briefly for registration.
	deadline := time.Now().Add(2 * time.Second)
	var clients []ClientInfo
	for time.Now().Before(deadline) {
		r, err := http.Get(srv.URL + "/clients")
		if err == nil {
			_ = json.NewDecoder(r.Body).Decode(&clients)
			_ = r.Body.Close()
			if len(clients) == 1 {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(clients) != 1 || clients[0].Name != "DESKTOP-4DOACTB" {
		t.Fatalf("unexpected clients list: %+v", clients)
	}

	// 3. Connect through /connect bridge using "win-DESKTOP-4DOACTB".
	addr := strings.TrimPrefix(srv.URL, "http://")
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("tcp dial failed: %v", err)
	}
	defer conn.Close()

	_, err = conn.Write([]byte("GET /connect?target=win-DESKTOP-4DOACTB HTTP/1.1\r\nHost: " + addr + "\r\n\r\n"))
	if err != nil {
		t.Fatalf("write http connect failed: %v", err)
	}

	br := bufio.NewReader(conn)
	statusLine, err := br.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "200 Connection Established") {
		t.Fatalf("unexpected status line: %q err=%v", statusLine, err)
	}
	for {
		line, err := br.ReadString('\n')
		if err != nil || line == "\r\n" {
			break
		}
	}

	payload := "SSH-2.0-TestBridge\r\n"
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatalf("write payload failed: %v", err)
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(br, buf); err != nil {
		t.Fatalf("read echoed payload failed: %v", err)
	}
	if string(buf) != payload {
		t.Fatalf("got %q, want %q", string(buf), payload)
	}
}

func TestWebIndexAndAdminAuthLogging(t *testing.T) {
	dir := t.TempDir()
	authLog := filepath.Join(dir, "auth.log")
	agentFile := filepath.Join(dir, "support-agent.exe")
	if err := os.WriteFile(agentFile, []byte("MZ-dummy"), 0o644); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(NewServerWithConfig(Config{
		EnrollToken:   "tok",
		AdminUser:     "admin",
		AdminPass:     "s3cr3t",
		AgentFilePath: agentFile,
		AuthLogPath:   authLog,
	}).ServePublic())
	defer srv.Close()

	// Public index page
	resp, err := http.Get(srv.URL + "/")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("GET / failed: err=%v resp=%v", err, resp)
	}
	_ = resp.Body.Close()

	// Download endpoint requires admin auth
	dlReq, _ := http.NewRequest("GET", srv.URL+"/download/support-agent.exe", nil)
	dlReq.SetBasicAuth("admin", "s3cr3t")
	dlResp, err := http.DefaultClient.Do(dlReq)
	if err != nil || dlResp.StatusCode != 200 {
		t.Fatalf("GET /download/support-agent.exe failed: err=%v resp=%v", err, dlResp)
	}
	_ = dlResp.Body.Close()

	// Admin without auth redirects to /login (302), while /admin/api/clients returns 401
	noRedirectClient := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	redirResp, err := noRedirectClient.Get(srv.URL + "/admin")
	if err != nil || redirResp.StatusCode != http.StatusFound {
		t.Fatalf("expected 302 redirect on /admin, got err=%v resp=%v", err, redirResp)
	}
	_ = redirResp.Body.Close()

	// Admin with wrong credentials on /admin/api/clients logs AUTH_FAIL
	req, _ := http.NewRequest("GET", srv.URL+"/admin/api/clients", nil)
	req.SetBasicAuth("admin", "wrongpass")
	req.Header.Set("X-Real-IP", "203.0.113.42")
	badResp, err := http.DefaultClient.Do(req)
	if err != nil || badResp.StatusCode != 401 {
		t.Fatalf("expected 401, got err=%v resp=%v", err, badResp)
	}
	_ = badResp.Body.Close()

	logBytes, err := os.ReadFile(authLog)
	if err != nil || !strings.Contains(string(logBytes), "AUTH_FAIL ip=203.0.113.42") {
		t.Fatalf("expected AUTH_FAIL log entry, got %q (err=%v)", string(logBytes), err)
	}

	// Admin with valid credentials succeeds and sets session cookie
	req2, _ := http.NewRequest("GET", srv.URL+"/admin", nil)
	req2.SetBasicAuth("admin", "s3cr3t")
	okResp, err := http.DefaultClient.Do(req2)
	if err != nil || okResp.StatusCode != 200 {
		t.Fatalf("expected 200, got err=%v resp=%v", err, okResp)
	}
	cookies := okResp.Cookies()
	_ = okResp.Body.Close()

	// Subsequent request using only the session cookie (e.g., mobile WebSocket) succeeds without Basic Auth
	req3, _ := http.NewRequest("GET", srv.URL+"/admin/api/clients", nil)
	for _, c := range cookies {
		req3.AddCookie(c)
	}
	cookieResp, err := http.DefaultClient.Do(req3)
	if err != nil || cookieResp.StatusCode != 200 {
		t.Fatalf("expected 200 with session cookie, got err=%v resp=%v", err, cookieResp)
	}
	_ = cookieResp.Body.Close()
}

func TestRegistryOfflinePersistenceAndMarkers(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "clients.json")
	reg := NewRegistry(statePath)
	reg.Register("id-1", "PC-ALPHA", "User", "1.2.3.4", nil)
	reg.Unregister("id-1", nil)

	// Reload from disk in a fresh Registry -> should still exist as offline
	reg2 := NewRegistry(statePath)
	list := reg2.List()
	if len(list) != 1 || list[0].Name != "PC-ALPHA" || list[0].Online {
		t.Fatalf("expected 1 offline client PC-ALPHA, got %+v", list)
	}
}

func TestAutoGroupByExternalIP(t *testing.T) {
	reg := NewRegistry()
	reg.Register("c1", "PC-1", "User", "203.0.113.50", nil)
	reg.Register("c2", "PC-2", "User", "203.0.113.50", nil)

	var g1, g2 string
	for _, c := range reg.List() {
		if c.ID == "c1" {
			g1 = c.Group
		}
		if c.ID == "c2" {
			g2 = c.Group
		}
	}
	if g1 != "Сеть 203.0.113.50" || g2 != "Сеть 203.0.113.50" {
		t.Fatalf("expected both in 'Сеть 203.0.113.50', got g1=%q g2=%q", g1, g2)
	}

	reg.RenameGroup("Сеть 203.0.113.50", "Офис 1")
	reg.Register("c3", "PC-3", "User", "203.0.113.50", nil)
	for _, c := range reg.List() {
		if c.ID == "c3" && c.Group != "Офис 1" {
			t.Fatalf("expected c3 to inherit 'Офис 1', got %q", c.Group)
		}
	}
}

func TestRateLimiterAndAdminAPIs(t *testing.T) {
	dir := t.TempDir()
	agentFile := filepath.Join(dir, "support-agent.exe")
	_ = os.WriteFile(agentFile, []byte("MZ-v1"), 0o644)

	hubSrv := NewServerWithConfig(Config{
		EnrollToken:   "tok",
		AdminUser:     "admin",
		AdminPass:     "s3cr3t",
		AgentFilePath: agentFile,
		AgentVersion:  "1.1.0",
		StatePath:     filepath.Join(dir, "clients.json"),
	})
	hubSrv.registry.Register("c1", "PC-1", "User", "1.1.1.1", nil)

	srv := httptest.NewServer(hubSrv.ServePublic())
	defer srv.Close()

	// 1. /agent/version returns sha256
	vResp, err := http.Get(srv.URL + "/agent/version")
	if err != nil || vResp.StatusCode != 200 {
		t.Fatalf("version failed: %v", err)
	}
	_ = vResp.Body.Close()

	// 2. /telemetry updates client metrics
	telBody := `{"os_version":"Windows 11","agent_version":"1.1.0","uptime_sec":3600,"disk_free_gb":120.5}`
	telReq, _ := http.NewRequest("POST", srv.URL+"/telemetry", bytes.NewBufferString(telBody))
	telReq.Header.Set("Authorization", "Bearer tok")
	telReq.Header.Set("X-Client-ID", "c1")
	telResp, err := http.DefaultClient.Do(telReq)
	if err != nil || telResp.StatusCode != 204 {
		t.Fatalf("telemetry failed: err=%v resp=%v", err, telResp)
	}
	_ = telResp.Body.Close()

	// 3. /admin/api/meta updates note and important
	metaReq, _ := http.NewRequest("POST", srv.URL+"/admin/api/meta", bytes.NewBufferString(`{"id":"c1","note":"Касса 1","important":true}`))
	metaReq.SetBasicAuth("admin", "s3cr3t")
	metaResp, err := http.DefaultClient.Do(metaReq)
	if err != nil || metaResp.StatusCode != 204 {
		t.Fatalf("meta failed: err=%v resp=%v", err, metaResp)
	}
	_ = metaResp.Body.Close()

	// 4. Rate limiter triggers 429 after 5 failed attempts from same CF-Connecting-IP
	for i := 0; i < 5; i++ {
		badReq, _ := http.NewRequest("GET", srv.URL+"/admin", nil)
		badReq.SetBasicAuth("admin", "bad")
		badReq.Header.Set("CF-Connecting-IP", "198.51.100.7")
		r, _ := http.DefaultClient.Do(badReq)
		if r != nil {
			_ = r.Body.Close()
		}
	}
	banReq, _ := http.NewRequest("GET", srv.URL+"/admin", nil)
	banReq.SetBasicAuth("admin", "s3cr3t")
	banReq.Header.Set("CF-Connecting-IP", "198.51.100.7")
	banResp, err := http.DefaultClient.Do(banReq)
	if err != nil || banResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 5 failures, got err=%v resp=%v", err, banResp)
	}
	_ = banResp.Body.Close()
}
