package hub

import (
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLITokenStoreCreateVerifyRevoke(t *testing.T) {
	dir := t.TempDir()
	store := newCLITokenStore(filepath.Join(dir, "cli_tokens.json"))

	rec, raw, err := store.Create("MacBook-Misha")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if !strings.HasPrefix(raw, "sct_") || rec.ID == "" || rec.Name != "MacBook-Misha" {
		t.Fatalf("unexpected token record: rec=%+v raw=%q", rec, raw)
	}
	if _, ok := store.Verify(raw); !ok {
		t.Fatalf("Verify failed for valid token")
	}
	if _, ok := store.Verify("sct_invalid"); ok {
		t.Fatalf("Verify succeeded for invalid token")
	}

	// Reload from disk to verify persistence.
	store2 := newCLITokenStore(filepath.Join(dir, "cli_tokens.json"))
	if _, ok := store2.Verify(raw); !ok {
		t.Fatalf("Verify failed after reload")
	}
	if !store2.Revoke(rec.ID) {
		t.Fatalf("Revoke returned false")
	}
	if _, ok := store2.Verify(raw); ok {
		t.Fatalf("Verify succeeded after Revoke")
	}
}

func TestBearerTokenAuthOnAdminAPI(t *testing.T) {
	dir := t.TempDir()
	srv := NewServerWithConfig(Config{
		EnrollToken: "enroll-1",
		AdminUser:   "admin",
		AdminPass:   "secret",
		StatePath:   filepath.Join(dir, "clients.json"),
	})

	_, raw, err := srv.tokens.Create("Win-AGY")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/api/clients", nil)
	req.Header.Set("Authorization", "Bearer "+raw)
	rr := httptest.NewRecorder()
	srv.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid Bearer token, got %d (%s)", rr.Code, rr.Body.String())
	}

	reqBad := httptest.NewRequest(http.MethodGet, "/admin/api/clients", nil)
	reqBad.Header.Set("Authorization", "Bearer sct_wrong")
	rrBad := httptest.NewRecorder()
	srv.ServeHTTP(rrBad, reqBad)
	if rrBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with invalid Bearer token, got %d", rrBad.Code)
	}
}

func TestSecurityHardening(t *testing.T) {
	dir := t.TempDir()
	srv := NewServerWithConfig(Config{
		EnrollToken: "enroll-1",
		AdminUser:   "admin",
		AdminPass:   "secret",
		StatePath:   filepath.Join(dir, "clients.json"),
	})

	// 1. CheckOrigin allows same-host or empty Origin, blocks foreign Origin.
	reqEmpty := httptest.NewRequest(http.MethodGet, "https://support.example.com/admin/ws-ssh", nil)
	reqEmpty.Host = "support.example.com"
	if !srv.upgrader.CheckOrigin(reqEmpty) {
		t.Fatalf("expected empty Origin to be allowed")
	}
	reqSame := httptest.NewRequest(http.MethodGet, "https://support.example.com/admin/ws-ssh", nil)
	reqSame.Host = "support.example.com"
	reqSame.Header.Set("Origin", "https://support.example.com")
	if !srv.upgrader.CheckOrigin(reqSame) {
		t.Fatalf("expected same-host Origin to be allowed")
	}
	reqEvil := httptest.NewRequest(http.MethodGet, "https://support.example.com/admin/ws-ssh", nil)
	reqEvil.Host = "support.example.com"
	reqEvil.Header.Set("Origin", "https://evil.example.com")
	if srv.upgrader.CheckOrigin(reqEvil) {
		t.Fatalf("expected foreign Origin to be blocked")
	}

	// 2. Bearer token cannot create or list CLI tokens.
	_, raw, err := srv.tokens.Create("Laptop")
	if err != nil {
		t.Fatal(err)
	}
	reqTok := httptest.NewRequest(http.MethodGet, "/admin/api/cli-tokens", nil)
	reqTok.Header.Set("Authorization", "Bearer "+raw)
	rrTok := httptest.NewRecorder()
	srv.ServeHTTP(rrTok, reqTok)
	if rrTok.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Bearer token on /admin/api/cli-tokens, got %d", rrTok.Code)
	}

	// 3. Login over HTTPS sets Secure cookie.
	reqLogin := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=admin&password=secret"))
	reqLogin.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqLogin.Header.Set("X-Forwarded-Proto", "https")
	rrLogin := httptest.NewRecorder()
	srv.ServeHTTP(rrLogin, reqLogin)
	cookies := rrLogin.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].Secure {
		t.Fatalf("expected Secure cookie on HTTPS login, got %+v", cookies)
	}
}

func TestCheckSSHBanner(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			_, _ = c.Write([]byte("SSH-2.0-OpenSSH_for_Windows_8.1\r\n"))
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	if !checkSSHBanner(port) {
		t.Fatalf("expected checkSSHBanner(%d) to return true", port)
	}
	if checkSSHBanner(1) {
		t.Fatalf("expected checkSSHBanner(1) to return false")
	}
}
