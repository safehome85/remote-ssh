package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestWifiStoreDeduplicationAndPersistence(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "clients.json")
	st := newWifiStore(statePath)

	st.Upsert("PC-1", []WifiProfile{
		{SSID: "OfficeNet", Password: "secret1"},
		{SSID: "GuestNet", Password: ""},
		{SSID: "OfficeNet", Password: "secret1"},
	})
	st.Upsert("PC-2", []WifiProfile{
		{SSID: "OfficeNet", Password: ""},
		{SSID: "GuestNet", Password: "guestpass"},
	})

	list := st.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 deduplicated entries, got %d", len(list))
	}
	if list[0].SSID != "GuestNet" || list[0].Password != "guestpass" {
		t.Fatalf("unexpected GuestNet entry: %+v", list[0])
	}
	if list[1].SSID != "OfficeNet" || list[1].Password != "secret1" {
		t.Fatalf("unexpected OfficeNet entry (empty password should not overwrite): %+v", list[1])
	}
	if len(list[1].Sources) != 2 || list[1].Sources[0] != "PC-1" || list[1].Sources[1] != "PC-2" {
		t.Fatalf("unexpected sources: %+v", list[1].Sources)
	}

	// Reload from disk to verify persistence.
	st2 := newWifiStore(statePath)
	list2 := st2.List()
	if len(list2) != 2 {
		t.Fatalf("expected 2 entries after reload, got %d", len(list2))
	}
	if !st2.Delete("GuestNet") {
		t.Fatalf("expected Delete(GuestNet) to return true")
	}
	if len(st2.List()) != 1 {
		t.Fatalf("expected 1 entry after delete, got %d", len(st2.List()))
	}
}

func TestHandleAPIWifi(t *testing.T) {
	dir := t.TempDir()
	reg := NewRegistry(filepath.Join(dir, "clients.json"))
	reg.RegisterAndroid("dev-1", "MiTV", "11", "1.0", "10.0.0.2", "1.2.3.4", 100, 10, 50, "CafeWifi", -55, "latte123", "", "", "", "", "", "", 0)

	srv := NewServerWithConfig(Config{
		AdminUser: "admin",
		AdminPass: "pass",
		StatePath: filepath.Join(dir, "clients.json"),
	})

	req := httptest.NewRequest(http.MethodGet, "/admin/api/wifi", nil)
	req.SetBasicAuth("admin", "pass")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /admin/api/wifi status = %d", rec.Code)
	}

	var got []WifiEntry
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got) != 1 || got[0].SSID != "CafeWifi" || got[0].Password != "latte123" {
		t.Fatalf("unexpected migrated wifi list: %+v", got)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/admin/api/wifi?ssid=CafeWifi", nil)
	delReq.SetBasicAuth("admin", "pass")
	delRec := httptest.NewRecorder()
	srv.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE /admin/api/wifi status = %d", delRec.Code)
	}
	if len(srv.wifi.List()) != 0 {
		t.Fatalf("expected empty wifi store after delete")
	}
}
