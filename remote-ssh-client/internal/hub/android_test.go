package hub

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestAndroidWSRegisterAndExec(t *testing.T) {
	dir := t.TempDir()
	srv := NewServerWithConfig(Config{
		EnrollToken: "tok-android",
		AdminUser:   "admin",
		AdminPass:   "secret",
		StatePath:   filepath.Join(dir, "clients.json"),
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws-android?token=tok-android"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial /ws-android: %v", err)
	}
	defer ws.Close()

	if err := ws.WriteJSON(map[string]any{
		"type":            "hello",
		"id":              "andr-1",
		"model":           "Xiaomi Mi Box S",
		"android_version": "12",
		"local_ip":        "192.168.1.55",
		"battery":         -1,
	}); err != nil {
		t.Fatal(err)
	}

	// Mock Android agent command handler.
	go func() {
		for {
			var cmd struct {
				Type   string `json:"type"`
				ReqID  string `json:"req_id"`
				Action string `json:"action"`
			}
			if err := ws.ReadJSON(&cmd); err != nil {
				return
			}
			_ = ws.WriteJSON(map[string]any{
				"type":   "resp",
				"req_id": cmd.ReqID,
				"ok":     true,
				"data":   "uid=2000(shell)",
			})
		}
	}()

	// Wait briefly for registration.
	deadline := time.Now().Add(2 * time.Second)
	var sess *androidSession
	for time.Now().Before(deadline) {
		if s, _, ok := srv.lookupAndroid("Xiaomi-Mi-Box-S"); ok {
			sess = s
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if sess == nil {
		t.Fatalf("android device not registered")
	}

	out, err := sess.call("exec", map[string]any{"command": "id"}, 2*time.Second)
	if err != nil || out != "uid=2000(shell)" {
		t.Fatalf("unexpected exec output: out=%q err=%v", out, err)
	}
}

func TestAndroidExtendedActions(t *testing.T) {
	dir := t.TempDir()
	srv := NewServerWithConfig(Config{
		EnrollToken: "tok-android",
		AdminUser:   "admin",
		AdminPass:   "secret",
		StatePath:   filepath.Join(dir, "clients.json"),
	})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws-android?token=tok-android"
	ws, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	if err := ws.WriteJSON(map[string]any{
		"type":            "hello",
		"id":              "andr-2",
		"model":           "Kiosk-Tab",
		"android_version": "13",
		"local_ip":        "192.168.1.88",
		"battery":         95,
	}); err != nil {
		t.Fatal(err)
	}

	go func() {
		for {
			var cmd struct {
				ReqID  string `json:"req_id"`
				Action string `json:"action"`
			}
			if err := ws.ReadJSON(&cmd); err != nil {
				return
			}
			_ = ws.WriteJSON(map[string]any{
				"type":   "resp",
				"req_id": cmd.ReqID,
				"ok":     true,
				"data":   "ok:" + cmd.Action,
			})
		}
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, ok := srv.lookupAndroid("andr-2"); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	reqApp, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/android/app-action", strings.NewReader(`{"id":"andr-2","package":"com.demo","action":"launch"}`))
	reqApp.SetBasicAuth("admin", "secret")
	respApp, err := http.DefaultClient.Do(reqApp)
	if err != nil || respApp.StatusCode != http.StatusOK {
		t.Fatalf("app-action failed: err=%v resp=%v", err, respApp)
	}
	respApp.Body.Close()

	reqDev, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/android/device-action", strings.NewReader(`{"id":"andr-2","action":"vol_up"}`))
	reqDev.SetBasicAuth("admin", "secret")
	respDev, err := http.DefaultClient.Do(reqDev)
	if err != nil || respDev.StatusCode != http.StatusOK {
		t.Fatalf("device-action failed: err=%v resp=%v", err, respDev)
	}
	respDev.Body.Close()

	reqLog, _ := http.NewRequest(http.MethodGet, ts.URL+"/admin/api/android/logcat?id=andr-2", nil)
	reqLog.SetBasicAuth("admin", "secret")
	respLog, err := http.DefaultClient.Do(reqLog)
	if err != nil || respLog.StatusCode != http.StatusOK {
		t.Fatalf("logcat failed: err=%v resp=%v", err, respLog)
	}
	respLog.Body.Close()

	if err := os.WriteFile(filepath.Join(dir, "support-agent.apk"), []byte("PK-dummy-apk"), 0644); err != nil {
		t.Fatal(err)
	}
	reqUpd, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/android/update-agent", strings.NewReader(`{"ids":["andr-2"]}`))
	reqUpd.SetBasicAuth("admin", "secret")
	respUpd, err := http.DefaultClient.Do(reqUpd)
	if err != nil || respUpd.StatusCode != http.StatusOK {
		t.Fatalf("update-agent failed: err=%v resp=%v", err, respUpd)
	}
	respUpd.Body.Close()

	reqScr, _ := http.NewRequest(http.MethodGet, ts.URL+"/admin/api/android/screenshot?id=andr-2", nil)
	reqScr.SetBasicAuth("admin", "secret")
	respScr, err := http.DefaultClient.Do(reqScr)
	if err != nil || respScr.StatusCode != http.StatusOK {
		t.Fatalf("screenshot failed: err=%v resp=%v", err, respScr)
	}
	respScr.Body.Close()

	reqInp, _ := http.NewRequest(http.MethodPost, ts.URL+"/admin/api/android/input", strings.NewReader(`{"id":"andr-2","type":"key","key":"home"}`))
	reqInp.SetBasicAuth("admin", "secret")
	respInp, err := http.DefaultClient.Do(reqInp)
	if err != nil || respInp.StatusCode != http.StatusOK {
		t.Fatalf("input failed: err=%v resp=%v", err, respInp)
	}
	respInp.Body.Close()
}
