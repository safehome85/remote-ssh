package hub

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidateWinUsername(t *testing.T) {
	valid := []string{"User", "Администратор", "ivan.petrov", "support_1"}
	for _, u := range valid {
		if err := validateWinUsername(u); err != nil {
			t.Fatalf("expected %q to be valid, got %v", u, err)
		}
	}

	invalid := []string{"", "   ", "this_username_is_too_long_for_windows", `bad\user`, "bad/user", "bad:user", "bad;user", "..."}
	for _, u := range invalid {
		if err := validateWinUsername(u); err == nil {
			t.Fatalf("expected %q to be invalid", u)
		}
	}
}

func TestIsProtectedSystemAccount(t *testing.T) {
	if !isProtectedSystemAccount("DefaultAccount") || !isProtectedSystemAccount("wdagutilityaccount") {
		t.Fatal("expected built-in system accounts to be protected")
	}
	if isProtectedSystemAccount("User") || isProtectedSystemAccount("Administrator") {
		t.Fatal("normal/admin accounts should not be flagged as protected system accounts")
	}
}

func TestB64UTF8(t *testing.T) {
	pw := `P@ss'w0rd"123$Привет!`
	got, err := base64.StdEncoding.DecodeString(b64UTF8(pw))
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if string(got) != pw {
		t.Fatalf("mismatch: got %q, want %q", string(got), pw)
	}
}

func TestUserEndpointsAuthAndGuards(t *testing.T) {
	s := NewServerWithConfig(Config{
		EnrollToken: "tok",
		AdminUser:   "admin",
		AdminPass:   "pass",
	})
	// Register an online Windows client and an online Android client
	s.registry.RegisterSSH("win-1", "PC-1", `PC-1\User`, "127.0.0.1", 10001)
	s.registry.RegisterAndroid("andr-1", "Pixel", "14", "1.0", "10.0.0.2", "127.0.0.1", 90, 10, 50, "", 0, "", "", "", "", "", "", "", 0)

	// 1. Unauthorized request must be rejected
	req := httptest.NewRequest(http.MethodGet, "/admin/api/users?id=win-1", nil)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}

	// Helper to send authenticated POST
	postAuth := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		r.SetBasicAuth("admin", "pass")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}

	// 2. Non-Windows client must return 400
	w := postAuth("/admin/api/users/password", `{"id":"andr-1","username":"User","password":"123"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for android client, got %d (%s)", w.Code, w.Body.String())
	}

	// 3. Protected system account cannot be deleted
	w = postAuth("/admin/api/users/action", `{"id":"win-1","username":"DefaultAccount","action":"delete"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for protected account delete, got %d (%s)", w.Code, w.Body.String())
	}

	// 4. Current SSH user cannot be deleted, disabled, or demoted
	for _, act := range []string{"delete", "disable", "remove_admin"} {
		w = postAuth("/admin/api/users/action", `{"id":"win-1","username":"User","action":"`+act+`"}`)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s on current SSH user, got %d (%s)", act, w.Code, w.Body.String())
		}
	}

	// 5. Unsupported action rejected
	w = postAuth("/admin/api/users/action", `{"id":"win-1","username":"Guest","action":"nuke"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for unsupported action, got %d", w.Code)
	}
}
