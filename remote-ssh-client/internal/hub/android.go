package hub

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type androidResp struct {
	OK    bool   `json:"ok"`
	Data  string `json:"data"`
	Error string `json:"error"`
}

type androidSession struct {
	id         string
	ws         *websocket.Conn
	writeMu    sync.Mutex
	mu         sync.Mutex
	pending    map[string]chan androidResp
	screenSubs map[chan []byte]struct{}
}

type androidHub struct {
	mu       sync.RWMutex
	sessions map[string]*androidSession
}

func newAndroidHub() *androidHub {
	return &androidHub{sessions: make(map[string]*androidSession)}
}

func (h *androidHub) set(id string, sess *androidSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if old, ok := h.sessions[id]; ok && old != sess {
		_ = old.ws.Close()
	}
	h.sessions[id] = sess
}

func (h *androidHub) remove(id string, sess *androidSession) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if cur, ok := h.sessions[id]; ok && cur == sess {
		delete(h.sessions, id)
		return true
	}
	return false
}

func (h *androidHub) get(id string) (*androidSession, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	s, ok := h.sessions[id]
	return s, ok
}

func (s *androidSession) writeJSON(v any) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.ws.WriteJSON(v)
}

func (s *androidSession) call(action string, params map[string]any, timeout time.Duration) (string, error) {
	var rb [8]byte
	_, _ = rand.Read(rb[:])
	reqID := hex.EncodeToString(rb[:])
	ch := make(chan androidResp, 1)

	s.mu.Lock()
	s.pending[reqID] = ch
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.pending, reqID)
		s.mu.Unlock()
	}()

	if err := s.writeJSON(map[string]any{
		"type":   "cmd",
		"req_id": reqID,
		"action": action,
		"params": params,
	}); err != nil {
		return "", err
	}

	select {
	case resp := <-ch:
		if !resp.OK {
			if resp.Error == "" {
				resp.Error = "android command failed"
			}
			return resp.Data, fmt.Errorf("%s", resp.Error)
		}
		return resp.Data, nil
	case <-time.After(timeout):
		return "", fmt.Errorf("android command %q timed out", action)
	}
}

func (s *androidSession) addScreenSub(ch chan []byte) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.screenSubs[ch] = struct{}{}
	return len(s.screenSubs)
}

func (s *androidSession) removeScreenSub(ch chan []byte) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.screenSubs, ch)
	return len(s.screenSubs)
}

func (s *androidSession) broadcastFrame(frame []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.screenSubs {
		select {
		case ch <- frame:
		default:
		}
	}
}

func (s *Server) lookupAndroid(targetOrID string) (*androidSession, ClientInfo, bool) {
	_, _, info, ok := s.registry.LookupTarget(targetOrID)
	if !ok {
		// Also try direct ID lookup even if no ssh port
		for _, c := range s.registry.List() {
			if c.ID == targetOrID || strings.EqualFold(c.Name, targetOrID) {
				info = c
				ok = true
				break
			}
		}
	}
	if !ok || info.Platform != "android" {
		return nil, ClientInfo{}, false
	}
	sess, sok := s.android.get(info.ID)
	return sess, info, sok
}

func (s *Server) handleAndroidWS(w http.ResponseWriter, r *http.Request) {
	tok := r.Header.Get("X-Enroll-Token")
	if tok == "" {
		tok = r.URL.Query().Get("token")
	}
	if s.cfg.EnrollToken == "" || tok != s.cfg.EnrollToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()

	_, rawHello, err := ws.ReadMessage()
	if err != nil {
		return
	}
	var hello struct {
		Type           string  `json:"type"`
		ID             string  `json:"id"`
		Model          string  `json:"model"`
		AndroidVersion string  `json:"android_version"`
		AgentVersion   string  `json:"agent_version"`
		LocalIP        string  `json:"local_ip"`
		Battery        int     `json:"battery"`
		DiskFreeGB     float64 `json:"disk_free_gb"`
		RAMPercent     float64 `json:"ram_percent"`
		WifiSSID       string  `json:"wifi_ssid"`
		WifiRSSI       int     `json:"wifi_rssi"`
		WifiPass       string  `json:"wifi_pass"`
		MacAddr        string  `json:"mac_addr"`
		ForegroundApp  string  `json:"foreground_app"`
		NetType        string  `json:"net_type"`
		NetMask        string  `json:"net_mask"`
		Gateway        string  `json:"gateway"`
		DNSServers     string  `json:"dns_servers"`
		LinkSpeedMbps  int     `json:"link_speed_mbps"`
	}
	if err := json.Unmarshal(rawHello, &hello); err != nil || hello.ID == "" {
		return
	}
	if s.registry.IsBlocked(hello.ID) {
		return
	}
	if hello.Model == "" {
		hello.Model = "Android-" + hello.ID
	}

	sess := &androidSession{
		id:         hello.ID,
		ws:         ws,
		pending:    make(map[string]chan androidResp),
		screenSubs: make(map[chan []byte]struct{}),
	}
	s.android.set(hello.ID, sess)
	rip := clientIP(r)
	name := s.registry.RegisterAndroid(hello.ID, hello.Model, hello.AndroidVersion, hello.AgentVersion, hello.LocalIP, rip, hello.Battery, hello.DiskFreeGB, hello.RAMPercent, hello.WifiSSID, hello.WifiRSSI, hello.WifiPass, hello.MacAddr, hello.ForegroundApp, hello.NetType, hello.NetMask, hello.Gateway, hello.DNSServers, hello.LinkSpeedMbps)
	s.recordClientWifi(name, hello.WifiSSID, hello.WifiPass, nil)
	log.Printf("android connected: name=%s id=%s ip=%s", name, hello.ID, rip)

	defer func() {
		if s.android.remove(hello.ID, sess) {
			if info, ok := s.registry.UnregisterAndroid(hello.ID); ok {
				log.Printf("android disconnected: name=%s id=%s", info.Name, hello.ID)
			}
		}
	}()

	for {
		mt, msg, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if mt == websocket.BinaryMessage {
			sess.broadcastFrame(msg)
			continue
		}
		var env struct {
			Type          string  `json:"type"`
			ReqID         string  `json:"req_id"`
			OK            bool    `json:"ok"`
			Data          string  `json:"data"`
			Error         string  `json:"error"`
			Battery       int     `json:"battery"`
			DiskFreeGB    float64 `json:"disk_free_gb"`
			RAMPercent    float64 `json:"ram_percent"`
			OSVersion     string  `json:"android_version"`
			AgentVersion  string  `json:"agent_version"`
			WifiSSID      string  `json:"wifi_ssid"`
			WifiRSSI      int     `json:"wifi_rssi"`
			WifiPass      string  `json:"wifi_pass"`
			MacAddr       string  `json:"mac_addr"`
			ForegroundApp string  `json:"foreground_app"`
			NetType       string  `json:"net_type"`
			NetMask       string  `json:"net_mask"`
			Gateway       string  `json:"gateway"`
			DNSServers    string  `json:"dns_servers"`
			LinkSpeedMbps int     `json:"link_speed_mbps"`
		}
		if err := json.Unmarshal(msg, &env); err != nil {
			continue
		}
		switch env.Type {
		case "resp":
			sess.mu.Lock()
			ch, ok := sess.pending[env.ReqID]
			sess.mu.Unlock()
			if ok {
				ch <- androidResp{OK: env.OK, Data: env.Data, Error: env.Error}
			}
		case "telemetry":
			s.registry.UpdateTelemetry(hello.ID, Telemetry{
				OSVersion:     "Android " + env.OSVersion,
				AgentVersion:  env.AgentVersion,
				DiskFreeGB:    env.DiskFreeGB,
				RAMPercent:    env.RAMPercent,
				WifiSSID:      env.WifiSSID,
				WifiRSSI:      env.WifiRSSI,
				WifiPass:      env.WifiPass,
				MacAddr:       env.MacAddr,
				ForegroundApp: env.ForegroundApp,
				NetType:       env.NetType,
				NetMask:       env.NetMask,
				Gateway:       env.Gateway,
				DNSServers:    env.DNSServers,
				LinkSpeedMbps: env.LinkSpeedMbps,
				UpdatedAt:     time.Now().UTC(),
			})
			s.recordClientWifi(name, env.WifiSSID, env.WifiPass, nil)
		}
	}
}

func (s *Server) handleAdminAndroidScreenWS(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	sess, info, ok := s.lookupAndroid(id)
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer ws.Close()

	ch := make(chan []byte, 4)
	if cnt := sess.addScreenSub(ch); cnt == 1 {
		_, _ = sess.call("screen_start", nil, 5*time.Second)
	}
	defer func() {
		if cnt := sess.removeScreenSub(ch); cnt == 0 {
			_, _ = sess.call("screen_stop", nil, 3*time.Second)
		}
	}()

	s.registry.AddAudit("ANDROID_SCREEN", info.Name, clientIP(r), "opened")

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, msg, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var inp map[string]any
			if json.Unmarshal(msg, &inp) == nil {
				act := "input"
				if t, _ := inp["type"].(string); t == "screen_config" {
					act = "screen_config"
				}
				_ = sess.writeJSON(map[string]any{
					"type":   "cmd",
					"req_id": "",
					"action": act,
					"params": inp,
				})
			}
		}
	}()

	for {
		select {
		case frame := <-ch:
			if err := ws.WriteMessage(websocket.BinaryMessage, frame); err != nil {
				return
			}
		case <-done:
			return
		}
	}
}

func (s *Server) handleAPIAndroidPackages(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	sess, _, ok := s.lookupAndroid(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	out, err := sess.call("packages", nil, 15*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}

func (s *Server) handleAPIAndroidInstallAPK(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := r.FormValue("id")
	sess, info, ok := s.lookupAndroid(id)
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Stream in 256KB base64 chunks to /sdcard/Download/<name> on device, then trigger install_apk.
	remotePath := "/sdcard/Download/" + filepath.Base(hdr.Filename)
	buf := make([]byte, 256*1024)
	first := true
	for {
		n, rerr := file.Read(buf)
		if n > 0 {
			_, err := sess.call("files_write", map[string]any{
				"path":   remotePath,
				"b64":    base64.StdEncoding.EncodeToString(buf[:n]),
				"append": !first,
			}, 20*time.Second)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			first = false
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			http.Error(w, rerr.Error(), http.StatusBadRequest)
			return
		}
	}

	out, err := sess.call("install_apk", map[string]any{"path": remotePath}, 30*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("ANDROID_INSTALL_APK", info.Name, clientIP(r), hdr.Filename)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

func (s *Server) apkFilePath() string {
	if s.cfg.StatePath != "" {
		return filepath.Join(filepath.Dir(s.cfg.StatePath), "support-agent.apk")
	}
	return "/var/lib/support-hub/support-agent.apk"
}

func (s *Server) handleDownloadAPK(w http.ResponseWriter, r *http.Request) {
	apkPath := s.apkFilePath()
	if _, err := os.Stat(apkPath); err != nil {
		http.Error(w, "support-agent.apk not found on server", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename=support-agent.apk")
	http.ServeFile(w, r, apkPath)
}

func (s *Server) handleDownloadSetupAndroidSH(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}
	baseURL := "https://" + host
	pkg := "kz.itstandart.supportagent"
	script := fmt.Sprintf(`#!/usr/bin/env bash
set -e
URL="%s"
TOKEN="%s"
PKG="%s"
TMP_APK="/tmp/support-agent.apk"
echo "[1/4] Downloading support-agent.apk..."
curl -fsSL "$URL/download/support-agent.apk" -o "$TMP_APK"
echo "[2/4] Installing APK via ADB..."
adb install -r -g "$TMP_APK"
echo "[3/4] Granting unattended permissions (MediaProjection, Accessibility, Storage, Battery)..."
adb shell appops set "$PKG" PROJECT_MEDIA allow || true
adb shell appops set "$PKG" MANAGE_EXTERNAL_STORAGE allow || true
adb shell appops set "$PKG" SYSTEM_ALERT_WINDOW allow || true
adb shell pm grant "$PKG" android.permission.WRITE_SECURE_SETTINGS || true
adb shell dumpsys deviceidle whitelist +"$PKG" || true
adb shell dpm set-device-owner "$PKG/$PKG.AdminReceiver" 2>/dev/null || adb shell dpm set-active-admin "$PKG/$PKG.AdminReceiver" 2>/dev/null || true
CUR_ACC=$(adb shell settings get secure enabled_accessibility_services | tr -d '\r')
SVC="$PKG/$PKG.RemoteAccessibilityService"
if [ "$CUR_ACC" = "null" ] || [ -z "$CUR_ACC" ]; then
  adb shell settings put secure enabled_accessibility_services "$SVC"
elif [[ "$CUR_ACC" != *"$SVC"* ]]; then
  adb shell settings put secure enabled_accessibility_services "$CUR_ACC:$SVC"
fi
adb shell settings put secure accessibility_enabled 1
echo "[4/4] Configuring & starting agent..."
adb shell am start-foreground-service -n "$PKG/$PKG.SupportService" --es url "$URL" --es token "$TOKEN" 2>/dev/null || \
adb shell am startservice -n "$PKG/$PKG.SupportService" --es url "$URL" --es token "$TOKEN" 2>/dev/null || \
adb shell am start -n "$PKG/$PKG.MainActivity" --es url "$URL" --es token "$TOKEN"
rm -f "$TMP_APK"
echo "Done! Device will appear in $URL/admin shortly."
`, baseURL, s.cfg.EnrollToken, pkg)
	w.Header().Set("Content-Disposition", "attachment; filename=setup-android.sh")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, script)
}

func (s *Server) handleDownloadSetupAndroidCMD(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}
	baseURL := "https://" + host
	pkg := "kz.itstandart.supportagent"
	script := fmt.Sprintf(`@echo off
set URL=%s
set TOKEN=%s
set PKG=%s
echo [1/4] Downloading support-agent.apk...
curl -fsSL "%%URL%%/download/support-agent.apk" -o "%%TEMP%%\support-agent.apk" || exit /b 1
echo [2/4] Installing APK via ADB...
adb install -r -g "%%TEMP%%\support-agent.apk" || exit /b 1
echo [3/4] Granting unattended permissions...
adb shell appops set %%PKG%% PROJECT_MEDIA allow
adb shell appops set %%PKG%% MANAGE_EXTERNAL_STORAGE allow
adb shell dumpsys deviceidle whitelist +%%PKG%%
adb shell settings put secure enabled_accessibility_services %%PKG%%/%%PKG%%.RemoteAccessibilityService
adb shell settings put secure accessibility_enabled 1
echo [4/4] Starting agent...
adb shell am start -n %%PKG%%/%%PKG%%.MainActivity --es url "%%URL%%" --es token "%%TOKEN%%"
del "%%TEMP%%\support-agent.apk"
echo Done!
pause
`, baseURL, s.cfg.EnrollToken, pkg)
	w.Header().Set("Content-Disposition", "attachment; filename=setup-android.cmd")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, script)
}

func (s *Server) handleAPIAndroidAppAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID      string `json:"id"`
		Package string `json:"package"`
		Action  string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Package == "" || req.Action == "" {
		http.Error(w, "id, package, and action are required", http.StatusBadRequest)
		return
	}
	sess, info, ok := s.lookupAndroid(req.ID)
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	out, err := sess.call("app_action", map[string]any{"package": req.Package, "action": req.Action}, 20*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("ANDROID_APP_"+strings.ToUpper(req.Action), info.Name, clientIP(r), req.Package)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

func (s *Server) handleAPIAndroidDeviceAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Action == "" {
		http.Error(w, "id and action are required", http.StatusBadRequest)
		return
	}
	sess, info, ok := s.lookupAndroid(req.ID)
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	out, err := sess.call("device_action", map[string]any{"action": req.Action}, 15*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	s.registry.AddAudit("ANDROID_DEV_"+strings.ToUpper(req.Action), info.Name, clientIP(r), out)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

func (s *Server) handleAPIAndroidLogcat(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	sess, _, ok := s.lookupAndroid(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	out, err := sess.call("logcat", nil, 15*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

type bulkAPKRes struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Output string `json:"output"`
	Error  string `json:"error,omitempty"`
}

func (s *Server) pushAPKToDevices(ids []string, filename string, apkBytes []byte) []bulkAPKRes {
	results := make([]bulkAPKRes, len(ids))
	var wg sync.WaitGroup
	remotePath := "/sdcard/Download/" + filepath.Base(filename)
	const chunkSz = 256 * 1024

	for i, id := range ids {
		wg.Add(1)
		go func(idx int, targetID string) {
			defer wg.Done()
			sess, info, ok := s.lookupAndroid(targetID)
			if !ok {
				results[idx] = bulkAPKRes{ID: targetID, Name: targetID, Error: "offline or not Android"}
				return
			}
			for off := 0; off < len(apkBytes); off += chunkSz {
				end := off + chunkSz
				if end > len(apkBytes) {
					end = len(apkBytes)
				}
				if _, err := sess.call("files_write", map[string]any{
					"path":   remotePath,
					"b64":    base64.StdEncoding.EncodeToString(apkBytes[off:end]),
					"append": off > 0,
				}, 20*time.Second); err != nil {
					results[idx] = bulkAPKRes{ID: targetID, Name: info.Name, Error: err.Error()}
					return
				}
			}
			out, err := sess.call("install_apk", map[string]any{"path": remotePath}, 30*time.Second)
			errMsg := ""
			if err != nil {
				errMsg = err.Error()
			}
			results[idx] = bulkAPKRes{ID: targetID, Name: info.Name, Output: out, Error: errMsg}
		}(i, id)
	}
	wg.Wait()
	return results
}

func (s *Server) handleAPIAndroidBulkAPK(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	rawIDs := strings.Split(r.FormValue("ids"), ",")
	var ids []string
	for _, id := range rawIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		http.Error(w, "ids are required", http.StatusBadRequest)
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()
	apkBytes, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	results := s.pushAPKToDevices(ids, hdr.Filename, apkBytes)
	s.registry.AddAudit("ANDROID_BULK_APK", fmt.Sprintf("%d devices", len(ids)), clientIP(r), hdr.Filename)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

func (s *Server) handleAPIAndroidUpdateAgent(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil || len(req.IDs) == 0 {
		http.Error(w, "ids are required", http.StatusBadRequest)
		return
	}
	apkBytes, err := os.ReadFile(s.apkFilePath())
	if err != nil {
		http.Error(w, "support-agent.apk not found on server", http.StatusNotFound)
		return
	}
	results := s.pushAPKToDevices(req.IDs, "support-agent.apk", apkBytes)
	s.registry.AddAudit("ANDROID_UPDATE_AGENT", fmt.Sprintf("%d devices", len(req.IDs)), clientIP(r), "server support-agent.apk")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(results)
}

func (s *Server) handleAPIAndroidScreenshot(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	sess, _, ok := s.lookupAndroid(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	b64, err := sess.call("screenshot", nil, 15*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"image_b64": b64})
}

func (s *Server) handleAPIAndroidInput(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	id, _ := req["id"].(string)
	sess, _, ok := s.lookupAndroid(id)
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	if err := sess.writeJSON(map[string]any{
		"type":   "cmd",
		"req_id": "",
		"action": "input",
		"params": req,
	}); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": "OK"})
}

func (s *Server) handleAPIAndroidLANScan(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	sess, _, ok := s.lookupAndroid(r.URL.Query().Get("id"))
	if !ok {
		http.Error(w, "android device offline", http.StatusBadGateway)
		return
	}
	out, err := sess.call("lan_scan", nil, 25*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(out))
}
