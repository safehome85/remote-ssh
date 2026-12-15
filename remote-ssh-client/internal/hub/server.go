package hub

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"

	"remote-ssh-client/internal/protocol"
)

// Config configures the hub server.
type Config struct {
	EnrollToken      string
	AdminUser        string
	AdminPass        string
	AgentFilePath    string
	InstallZipPath   string
	InstallCmdPath   string
	OpenSSHZipPath   string
	AgentVersion     string
	AuthLogPath      string
	StatePath        string
	SnippetsPath     string
	WebSSHKeyPath    string
	TelegramBotToken string
	TelegramChatID   string
}

// Server serves WebSocket tunnels from Windows agents, web UI, and local SSH bridge connections.
type Server struct {
	cfg      Config
	registry *Registry
	snippets *snippetStore
	wifi     *wifiStore
	pivot    *pivotPool
	tokens   *cliTokenStore
	android  *androidHub
	rscStore *mikroTikRSCStore
	limiter  *RateLimiter
	upgrader websocket.Upgrader
	mux      *http.ServeMux
	authMu   sync.Mutex
}

// NewServer constructs a hub HTTP server with only an enroll token.
func NewServer(enrollToken string) *Server {
	return NewServerWithConfig(Config{EnrollToken: enrollToken})
}

// NewServerWithConfig constructs a hub HTTP server with full web UI and auth options.
func NewServerWithConfig(cfg Config) *Server {
	s := &Server{
		cfg:      cfg,
		registry: NewRegistry(cfg.StatePath),
		snippets: newSnippetStore(cfg.SnippetsPath),
		limiter:  NewRateLimiter(5, 10*time.Minute, time.Hour),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				origin := r.Header.Get("Origin")
				if origin == "" {
					return true
				}
				u, err := url.Parse(origin)
				if err != nil {
					return false
				}
				host := r.Header.Get("X-Forwarded-Host")
				if host == "" {
					host = r.Host
				}
				return strings.EqualFold(u.Host, host)
			},
		},
		mux: http.NewServeMux(),
	}
	s.tokens = newCLITokenStore(s.cliTokensPath())
	s.wifi = newWifiStore(cfg.StatePath)
	s.pivot = newPivotPool()
	s.migrateWifiFromRegistry()
	s.android = newAndroidHub()
	s.rscStore = newMikroTikRSCStore()
	s.registerPublicRoutes(s.mux)
	s.mux.HandleFunc("/clients", s.handleClients)
	s.mux.HandleFunc("/connect", s.handleConnect)
	s.mux.HandleFunc("/internal/ssh-register", s.handleInternalSSHRegister)
	s.mux.HandleFunc("/internal/ssh-unregister", s.handleInternalSSHUnregister)
	go s.pingLoop()
	return s
}

func (s *Server) registerPublicRoutes(m *http.ServeMux) {
	m.HandleFunc("/", s.handleIndex)
	m.HandleFunc("/login", s.handleLogin)
	m.HandleFunc("/logout", s.handleLogout)
	m.HandleFunc("/download/support-agent.exe", s.handleDownload)
	m.HandleFunc("/download/support-agent-win64.exe", s.handleDownloadAgentPublic)
	m.HandleFunc("/download/support-install.zip", s.handleDownloadZip)
	m.HandleFunc("/download/install.cmd", s.handleDownloadCmd)
	m.HandleFunc("/download/OpenSSH-Win64.zip", s.handleDownloadOpenSSH)
	m.HandleFunc("/download/support-ctl/", s.handleDownloadCLI)
	m.HandleFunc("/download/support-agent.apk", s.handleDownloadAPK)
	m.HandleFunc("/download/setup-android.sh", s.handleDownloadSetupAndroidSH)
	m.HandleFunc("/download/setup-android.cmd", s.handleDownloadSetupAndroidCMD)
	m.HandleFunc("/download/support-ssh.pub", s.handleDownloadSupportSSHPub)
	m.HandleFunc("/download/mikrotik/", s.handleDownloadMikroTikRSC)
	m.HandleFunc("/mikrotik/checkin", s.handleMikroTikCheckin)
	m.HandleFunc("/admin/api/mikrotik/provision", s.handleAPIMikroTikProvision)
	m.HandleFunc("/admin/api/mikrotik/action", s.handleAPIMikroTikAction)
	m.HandleFunc("/admin/api/mikrotik/overview", s.handleAPIMikroTikOverview)
	m.HandleFunc("/admin/api/mikrotik/interfaces", s.handleAPIMikroTikInterfaces)
	m.HandleFunc("/admin/api/mikrotik/interfaces/action", s.handleAPIMikroTikInterfaceAction)
	m.HandleFunc("/admin/api/mikrotik/clients", s.handleAPIMikroTikClients)
	m.HandleFunc("/admin/api/mikrotik/clients/action", s.handleAPIMikroTikClientAction)
	m.HandleFunc("/admin/api/mikrotik/wifi", s.handleAPIMikroTikWifi)
	m.HandleFunc("/admin/api/mikrotik/wifi/update", s.handleAPIMikroTikWifiUpdate)
	m.HandleFunc("/admin/api/mikrotik/firewall", s.handleAPIMikroTikFirewall)
	m.HandleFunc("/admin/api/mikrotik/firewall/toggle", s.handleAPIMikroTikFirewallToggle)
	m.HandleFunc("/admin/api/mikrotik/diag", s.handleAPIMikroTikDiag)
	m.HandleFunc("/admin/api/mikrotik/backup", s.handleAPIMikroTikBackup)
	m.HandleFunc("/ws-android", s.handleAndroidWS)
	m.HandleFunc("/admin/ws-android-screen", s.handleAdminAndroidScreenWS)
	m.HandleFunc("/admin/api/android/packages", s.handleAPIAndroidPackages)
	m.HandleFunc("/admin/api/android/install-apk", s.handleAPIAndroidInstallAPK)
	m.HandleFunc("/admin/api/android/app-action", s.handleAPIAndroidAppAction)
	m.HandleFunc("/admin/api/android/device-action", s.handleAPIAndroidDeviceAction)
	m.HandleFunc("/admin/api/android/logcat", s.handleAPIAndroidLogcat)
	m.HandleFunc("/admin/api/android/bulk-apk", s.handleAPIAndroidBulkAPK)
	m.HandleFunc("/admin/api/android/update-agent", s.handleAPIAndroidUpdateAgent)
	m.HandleFunc("/admin/api/android/screenshot", s.handleAPIAndroidScreenshot)
	m.HandleFunc("/admin/api/android/input", s.handleAPIAndroidInput)
	m.HandleFunc("/admin/api/android/lanscan", s.handleAPIAndroidLANScan)
	m.HandleFunc("/agent/version", s.handleAgentVersion)
	m.HandleFunc("/speedtest", s.handleSpeedtest)
	m.HandleFunc("/telemetry", s.handleTelemetry)
	m.HandleFunc("/admin", s.handleAdmin)
	m.HandleFunc("/admin/api/clients", s.handleAPIClients)
	m.HandleFunc("/admin/api/meta", s.handleAPIMeta)
	m.HandleFunc("/admin/api/group/rename", s.handleAPIGroupRename)
	m.HandleFunc("/admin/api/block", s.handleAPIBlock)
	m.HandleFunc("/admin/api/delete", s.handleAPIDelete)
	m.HandleFunc("/admin/api/audit", s.handleAPIAudit)
	m.HandleFunc("/admin/api/action", s.handleAPIAction)
	m.HandleFunc("/admin/api/diagnose", s.handleAPIDiagnose)
	m.HandleFunc("/admin/api/startup", s.handleAPIStartup)
	m.HandleFunc("/admin/api/startup/toggle", s.handleAPIStartupToggle)
	m.HandleFunc("/admin/api/startup/bulk", s.handleAPIStartupBulk)
	m.HandleFunc("/admin/api/startup/delete", s.handleAPIStartupDelete)
	m.HandleFunc("/admin/api/tasks/action", s.handleAPITaskAction)
	m.HandleFunc("/admin/api/netmap", s.handleAPINetMap)
	m.HandleFunc("/admin/api/bulk", s.handleAPIBulk)
	m.HandleFunc("/admin/api/inventory", s.handleAPIInventory)
	m.HandleFunc("/admin/api/network", s.handleAPINetwork)
	m.HandleFunc("/admin/api/services", s.handleAPIServices)
	m.HandleFunc("/admin/api/services/action", s.handleAPIServiceAction)
	m.HandleFunc("/admin/api/processes", s.handleAPIProcesses)
	m.HandleFunc("/admin/api/processes/kill", s.handleAPIProcessKill)
	m.HandleFunc("/admin/api/printers", s.handleAPIPrinters)
	m.HandleFunc("/admin/api/printers/action", s.handleAPIPrinterAction)
	m.HandleFunc("/admin/api/printers/discover", s.handleAPIPrinterDiscover)
	m.HandleFunc("/admin/api/printers/probe", s.handleAPIPrinterProbe)
	m.HandleFunc("/admin/api/printers/driver-upload", s.handleAPIPrinterDriverUpload)
	m.HandleFunc("/admin/api/printers/connect", s.handleAPIPrinterConnect)
	m.HandleFunc("/admin/api/users", s.handleAPIUsers)
	m.HandleFunc("/admin/api/users/password", s.handleAPIUserPassword)
	m.HandleFunc("/admin/api/users/reset-pin", s.handleAPIUserResetPIN)
	m.HandleFunc("/admin/api/users/create", s.handleAPIUserCreate)
	m.HandleFunc("/admin/api/users/action", s.handleAPIUserAction)
	m.HandleFunc("/admin/api/lanscan", s.handleAPILANScan)
	m.HandleFunc("/admin/api/events", s.handleAPIEvents)
	m.HandleFunc("/admin/api/metrics", s.handleAPIMetrics)
	m.HandleFunc("/admin/api/ping", s.handleAPIPing)
	m.HandleFunc("/admin/api/snippets", s.handleAPISnippets)
	m.HandleFunc("/admin/api/snippets/delete", s.handleAPISnippetsDelete)
	m.HandleFunc("/admin/api/wifi", s.handleAPIWifi)
	m.HandleFunc("/admin/api/cli-tokens", s.handleAPICLITokens)
	m.HandleFunc("/admin/api/vnc/status", s.handleAPIVNCStatus)
	m.HandleFunc("/admin/api/vnc/install", s.handleAPIVNCInstall)
	m.HandleFunc("/admin/ws-vnc", s.handleWebVNC)
	m.HandleFunc("/admin/api/files/list", s.handleFilesList)
	m.HandleFunc("/admin/api/files/download", s.handleFilesDownload)
	m.HandleFunc("/admin/api/files/upload", s.handleFilesUpload)
	m.HandleFunc("/admin/api/files/delete", s.handleFilesDelete)
	m.HandleFunc("/admin/pivot/", s.handleLANPivot)
	m.HandleFunc("/admin/ws-ssh", s.handleWebSSH)
	m.HandleFunc("/health", s.handleHealth)
	m.HandleFunc("/ws", s.handleWS)
	m.HandleFunc("/ssh-ws", s.handleSSHWS)
}

// ServePublic returns a handler exposing only public/web endpoints (for Caddy).
func (s *Server) ServePublic() http.Handler {
	pub := http.NewServeMux()
	s.registerPublicRoutes(pub)
	return pub
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" && strings.Contains(r.Header.Get("Referer"), "/admin/pivot/") {
		if c, err := r.Cookie(pivotCookieName); err == nil && c.Value != "" {
			if s.requireAdmin(w, r) {
				http.Redirect(w, r, "/admin/pivot/"+c.Value+"/", http.StatusFound)
			}
			return
		}
	}
	if r.URL.Path != "/" {
		if s.tryPivotFallback(w, r) {
			return
		}
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>Удалённая помощь — IT Standart</title>
  <style>
    *{box-sizing:border-box}
    body{font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;background:linear-gradient(135deg,#f0f6ff 0%,#e2ecfb 100%);color:#1e293b;display:flex;min-height:100vh;align-items:center;justify-content:center;margin:0;padding:18px}
    .card{background:#ffffff;border:1px solid #dbeafe;border-radius:20px;padding:34px 30px;max-width:520px;width:100%;box-shadow:0 20px 50px rgba(37,99,235,.10)}
    .badge{display:inline-block;background:#eff6ff;color:#1d4ed8;font-size:12px;font-weight:600;padding:5px 12px;border-radius:999px;margin-bottom:12px}
    h1{margin:0 0 8px;font-size:24px;color:#0f172a}
    .lead{color:#475569;line-height:1.55;margin:0 0 22px;font-size:15px}
    .btn{display:block;width:100%;text-align:center;background:#2563eb;color:#fff;text-decoration:none;padding:15px 24px;border-radius:12px;font-weight:600;font-size:16px;box-shadow:0 8px 20px rgba(37,99,235,.25);transition:background .15s}
    .btn:hover{background:#1d4ed8}
    .steps{margin:24px 0 0;padding:0;list-style:none;display:flex;flex-direction:column;gap:12px}
    .step{display:flex;gap:12px;align-items:flex-start;background:#f8fafc;border:1px solid #e2e8f0;border-radius:12px;padding:12px 14px;font-size:14px;line-height:1.45;color:#334155}
    .num{flex:0 0 26px;height:26px;border-radius:50%;background:#2563eb;color:#fff;font-weight:700;font-size:13px;display:flex;align-items:center;justify-content:center}
    .tip{margin-top:16px;background:#fffbeb;border:1px solid #fde68a;color:#92400e;border-radius:12px;padding:12px 14px;font-size:13px;line-height:1.45}
    .foot{margin-top:22px;padding-top:14px;border-top:1px solid #f1f5f9;display:flex;justify-content:space-between;flex-wrap:wrap;gap:8px;font-size:12.5px}
    .foot a{color:#64748b;text-decoration:none}
    .foot a:hover{color:#2563eb}
  </style>
</head>
<body>
  <div class="card">
    <div class="badge">🛡 Безопасное подключение</div>
    <h1>Удалённая поддержка</h1>
    <p class="lead">Чтобы специалист мог подключиться к вашему компьютеру и помочь решить проблему, выполните 3 простых шага:</p>

    <a class="btn" href="/download/install.cmd">⬇ Скачать файл помощи (Windows)</a>

    <ul class="steps">
      <li class="step">
        <div class="num">1</div>
        <div><b>Скачайте файл</b>, нажав синюю кнопку выше. Он сохранится в папку «Загрузки» (файл <code>install.cmd</code>).</div>
      </li>
      <li class="step">
        <div class="num">2</div>
        <div><b>Откройте скачанный файл</b> и, если Windows попросит подтверждение (<i>«Разрешить вносить изменения?»</i>), нажмите <b>«Да»</b>.</div>
      </li>
      <li class="step">
        <div class="num">3</div>
        <div><b>Готово!</b> Подождите 10–15 секунд — окно закроется само, и ваш компьютер появится у специалиста.</div>
      </li>
    </ul>

    <div class="tip">
      <b>Если появилось синее окно «Система защиты Windows»:</b> нажмите <b>«Подробнее»</b> → <b>«Выполнить в любом случае»</b>.
    </div>

    <div class="foot">
      <a href="/download/support-agent.apk">📱 Приложение для Android</a>
      <a href="/admin">Вход для специалиста →</a>
    </div>
  </div>
</body>
</html>`)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	s.serveAgentBinary(w, r)
}

func (s *Server) handleDownloadAgentPublic(w http.ResponseWriter, r *http.Request) {
	s.serveAgentBinary(w, r)
}

func (s *Server) serveAgentBinary(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AgentFilePath == "" {
		http.Error(w, "agent binary not configured", http.StatusNotFound)
		return
	}
	if _, err := os.Stat(s.cfg.AgentFilePath); err != nil {
		http.Error(w, "agent binary not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Content-Disposition", `attachment; filename="support-agent.exe"`)
	http.ServeFile(w, r, s.cfg.AgentFilePath)
}

func (s *Server) handleDownloadZip(w http.ResponseWriter, r *http.Request) {
	if s.cfg.InstallZipPath == "" {
		http.Error(w, "installer zip not configured", http.StatusNotFound)
		return
	}
	if _, err := os.Stat(s.cfg.InstallZipPath); err != nil {
		http.Error(w, "installer zip not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="support-install.zip"`)
	http.ServeFile(w, r, s.cfg.InstallZipPath)
}

func (s *Server) handleDownloadCmd(w http.ResponseWriter, r *http.Request) {
	if s.cfg.InstallCmdPath == "" {
		http.Error(w, "install.cmd not configured", http.StatusNotFound)
		return
	}
	if _, err := os.Stat(s.cfg.InstallCmdPath); err != nil {
		http.Error(w, "install.cmd not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="install.cmd"`)
	http.ServeFile(w, r, s.cfg.InstallCmdPath)
}

func (s *Server) handleDownloadOpenSSH(w http.ResponseWriter, r *http.Request) {
	if s.cfg.OpenSSHZipPath == "" {
		http.Error(w, "OpenSSH-Win64.zip not configured", http.StatusNotFound)
		return
	}
	if _, err := os.Stat(s.cfg.OpenSSHZipPath); err != nil {
		http.Error(w, "OpenSSH-Win64.zip not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="OpenSSH-Win64.zip"`)
	http.ServeFile(w, r, s.cfg.OpenSSHZipPath)
}

func (s *Server) handleAgentVersion(w http.ResponseWriter, r *http.Request) {
	if s.cfg.AgentFilePath == "" {
		http.Error(w, "agent binary not configured", http.StatusNotFound)
		return
	}
	f, err := os.Open(s.cfg.AgentFilePath)
	if err != nil {
		http.Error(w, "agent binary not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		http.Error(w, "hash error", http.StatusInternalServerError)
		return
	}
	sum := hex.EncodeToString(h.Sum(nil))
	ver := s.cfg.AgentVersion
	if ver == "" {
		ver = sum[:8]
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"version": ver,
		"sha256":  sum,
	})
}

var speedtestPayload = make([]byte, 512*1024)

func (s *Server) handleSpeedtest(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r.Header.Get("Authorization")) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(speedtestPayload)
}

func (s *Server) pingLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	tick := 0
	for range ticker.C {
		tick++
		for _, item := range s.registry.OnlineSessions() {
			if item.Sess != nil {
				go func(id string, sess *yamux.Session) {
					rtt, err := sess.Ping()
					if err == nil {
						ms := float64(int(rtt.Seconds()*10000)) / 10
						s.registry.UpdateLatency(id, ms)
					}
				}(item.ID, item.Sess)
			} else if item.Platform == "mikrotik" && tick%30 == 0 {
				go s.pollMikroTikMetrics(item.ID)
			} else if item.LocalPort > 0 && tick%2 == 0 {
				go s.pollOpenSSHMetrics(item.ID)
			}
		}
		if tick%2 == 0 {
			s.registry.ExpireStaleMikroTik(10 * time.Minute)
		}
	}
}

func (s *Server) pollOpenSSHMetrics(id string) {
	start := time.Now()
	script := `
$os = (Get-CimInstance Win32_OperatingSystem)
$cpu = [math]::Round((Get-CimInstance Win32_Processor | Measure-Object -Property LoadPercentage -Average).Average, 1)
$ram = [math]::Round((($os.TotalVisibleMemorySize - $os.FreePhysicalMemory) / $os.TotalVisibleMemorySize) * 100, 1)
$disk = [math]::Round((Get-PSDrive C).Free / 1GB, 1)
$up = [int]((Get-Date) - $os.LastBootUpTime).TotalSeconds
[PSCustomObject]@{ os_version=$os.Caption; agent_version='openssh'; uptime_sec=$up; disk_free_gb=$disk; cpu_percent=$cpu; ram_percent=$ram } | ConvertTo-Json -Compress`
	out, _, err := s.execClientPS(id, script)
	if err != nil || out == "" {
		return
	}
	ms := float64(int(time.Since(start).Seconds()*1000)) / 10
	var tel Telemetry
	if json.Unmarshal([]byte(out), &tel) == nil {
		tel.LatencyMs = ms
		s.registry.UpdateTelemetry(id, tel)
	}
}

func (s *Server) handleAPIPing(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	sess, localPort, info, ok := s.registry.LookupTarget(id)
	if !ok {
		http.Error(w, "client offline", http.StatusNotFound)
		return
	}
	var ms float64
	if sess != nil {
		rtt, err := sess.Ping()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		ms = float64(int(rtt.Seconds()*10000)) / 10
	} else if localPort > 0 || info.Platform == "mikrotik" {
		start := time.Now()
		cli, _, err := s.dialClientSSH(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		_ = cli.Close()
		ms = float64(int(time.Since(start).Seconds()*10000)) / 10
	}
	s.registry.UpdateLatency(id, ms)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]float64{"latency_ms": ms})
}

func (s *Server) handleTelemetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authorized(r.Header.Get("Authorization")) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	clientID := strings.TrimSpace(r.Header.Get("X-Client-ID"))
	if clientID == "" {
		http.Error(w, "missing X-Client-ID", http.StatusBadRequest)
		return
	}
	var tel Telemetry
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&tel); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	s.registry.UpdateTelemetry(clientID, tel)
	w.WriteHeader(http.StatusNoContent)
}

const adminSessionCookie = "support_admin_session"

func (s *Server) signAdminSession(expUnix int64) string {
	mac := hmac.New(sha256.New, []byte(s.cfg.EnrollToken+":"+s.cfg.AdminPass))
	_, _ = fmt.Fprintf(mac, "%s:%d", s.cfg.AdminUser, expUnix)
	return fmt.Sprintf("%d.%s", expUnix, hex.EncodeToString(mac.Sum(nil)))
}

func (s *Server) validAdminCookie(r *http.Request) bool {
	c, err := r.Cookie(adminSessionCookie)
	if err != nil || c.Value == "" {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return false
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	expected := s.signAdminSession(exp)
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(expected)) == 1
}

func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) bool {
	if s.cfg.AdminUser == "" || s.cfg.AdminPass == "" {
		http.Error(w, "admin auth not configured", http.StatusServiceUnavailable)
		return false
	}
	ip := clientIP(r)
	if s.limiter.IsBanned(ip) {
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
		return false
	}
	if s.validAdminCookie(r) {
		s.limiter.Reset(ip)
		return true
	}
	if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		rawTok := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if _, ok := s.tokens.Verify(rawTok); ok {
			s.limiter.Reset(ip)
			return true
		}
		s.logAuthFailure(ip, "cli-token")
		s.registry.AddAudit("AUTH_FAIL", "cli-token", ip, "invalid bearer token")
		if s.limiter.RecordFailure(ip) {
			s.registry.AddAudit("IP_BANNED", ip, ip, "rate limit exceeded (1h)")
		}
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return false
	}
	user, pass, ok := r.BasicAuth()
	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(s.cfg.AdminUser)) == 1
	passOK := subtle.ConstantTimeCompare([]byte(pass), []byte(s.cfg.AdminPass)) == 1
	if !ok || !userOK || !passOK {
		if r.Header.Get("Authorization") != "" {
			s.logAuthFailure(ip, user)
			s.registry.AddAudit("AUTH_FAIL", user, ip, "invalid credentials")
			if s.limiter.RecordFailure(ip) {
				s.registry.AddAudit("IP_BANNED", ip, ip, "rate limit exceeded (1h)")
			}
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="Support Admin"`)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return false
	}
	s.limiter.Reset(ip)
	exp := time.Now().Add(7 * 24 * time.Hour).Unix()
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookie,
		Value:    s.signAdminSession(exp),
		Path:     "/",
		MaxAge:   7 * 24 * 3600,
		HttpOnly: true,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		SameSite: http.SameSiteLaxMode,
	})
	return true
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.validAdminCookie(r) {
		http.Redirect(w, r, "/admin", http.StatusFound)
		return
	}
	errMsg := ""
	if r.Method == http.MethodPost {
		ip := clientIP(r)
		if s.limiter.IsBanned(ip) {
			http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
			return
		}
		_ = r.ParseForm()
		user := strings.TrimSpace(r.FormValue("username"))
		pass := r.FormValue("password")
		userOK := subtle.ConstantTimeCompare([]byte(user), []byte(s.cfg.AdminUser)) == 1
		passOK := subtle.ConstantTimeCompare([]byte(pass), []byte(s.cfg.AdminPass)) == 1
		if userOK && passOK {
			s.limiter.Reset(ip)
			exp := time.Now().Add(7 * 24 * time.Hour).Unix()
			http.SetCookie(w, &http.Cookie{
				Name:     adminSessionCookie,
				Value:    s.signAdminSession(exp),
				Path:     "/",
				MaxAge:   7 * 24 * 3600,
				HttpOnly: true,
				Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
				SameSite: http.SameSiteLaxMode,
			})
			http.Redirect(w, r, "/admin", http.StatusFound)
			return
		}
		s.logAuthFailure(ip, user)
		s.registry.AddAudit("AUTH_FAIL", user, ip, "invalid login form credentials")
		if s.limiter.RecordFailure(ip) {
			s.registry.AddAudit("IP_BANNED", ip, ip, "rate limit exceeded (1h)")
		}
		errMsg = "Неверный логин или пароль"
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	errHTML := ""
	if errMsg != "" {
		errHTML = `<div style="background:rgba(239,68,68,.2);border:1px solid rgba(239,68,68,.4);color:#fca5a5;padding:10px;border-radius:8px;margin-bottom:14px;font-size:13px">` + errMsg + `</div>`
	}
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>Вход — Support Hub</title>
  <style>
    body{font-family:system-ui,-apple-system,sans-serif;background:#0f172a;color:#e2e8f0;display:flex;min-height:100vh;align-items:center;justify-content:center;margin:0;padding:16px}
    .card{background:#1e293b;border:1px solid #334155;border-radius:14px;padding:28px;max-width:380px;width:100%%}
    h1{margin:0 0 18px;font-size:20px;text-align:center}
    label{display:block;font-size:13px;color:#94a3b8;margin-bottom:6px}
    input{width:100%%;box-sizing:border-box;background:#0f172a;border:1px solid #334155;color:#e2e8f0;padding:10px 12px;border-radius:8px;font-size:15px;margin-bottom:14px}
    button{width:100%%;background:#2563eb;border:none;color:#fff;padding:12px;border-radius:8px;font-size:15px;font-weight:600;cursor:pointer}
    button:hover{background:#1d4ed8}
  </style>
</head>
<body>
  <form class="card" method="POST" action="/login">
    <h1>Support Hub</h1>
    %s
    <label for="username">Логин</label>
    <input id="username" name="username" type="text" autocomplete="username" required autofocus>
    <label for="password">Пароль</label>
    <input id="password" name="password" type="password" autocomplete="current-password" required>
    <button type="submit">Войти</button>
  </form>
</body>
</html>`, errHTML)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/login", http.StatusFound)
}

func (s *Server) handleAdmin(w http.ResponseWriter, r *http.Request) {
	if !s.validAdminCookie(r) && r.Header.Get("Authorization") == "" {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if !s.requireAdmin(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, adminDashboardHTML)
}

func (s *Server) handleAPIClients(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	clients := s.sortedClients()
	for i := range clients {
		clients[i].Metrics = nil
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(clients)
}

func (s *Server) handleAPIMeta(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID        string `json:"id"`
		Note      string `json:"note"`
		Group     string `json:"group"`
		Important bool   `json:"important"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !s.registry.SetMeta(req.ID, req.Note, req.Group, req.Important) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAPIGroupRename(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		OldName string `json:"old_name"`
		NewName string `json:"new_name"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.registry.RenameGroup(req.OldName, req.NewName)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAPIBlock(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID      string `json:"id"`
		Blocked bool   `json:"blocked"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !s.registry.SetBlocked(req.ID, req.Blocked) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAPIDelete(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if !s.registry.Delete(req.ID) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAPIAudit(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.registry.ListAudit())
}

func (s *Server) sortedClients() []ClientInfo {
	clients := s.registry.List()
	sort.Slice(clients, func(i, j int) bool {
		if clients[i].Online != clients[j].Online {
			return clients[i].Online
		}
		return clients[i].Name < clients[j].Name
	})
	return clients
}

func (s *Server) logAuthFailure(ip, user string) {
	if s.cfg.AuthLogPath == "" {
		return
	}
	s.authMu.Lock()
	defer s.authMu.Unlock()
	f, err := os.OpenFile(s.cfg.AuthLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s AUTH_FAIL ip=%s user=%q\n", time.Now().UTC().Format(time.RFC3339), ip, user)
}

func clientIP(r *http.Request) string {
	if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
		return cf
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *Server) handleSSHWS(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r.Header.Get("Authorization")) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	tcpConn, err := net.DialTimeout("tcp", "127.0.0.1:22", 5*time.Second)
	if err != nil {
		http.Error(w, "local sshd unavailable", http.StatusBadGateway)
		return
	}
	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		_ = tcpConn.Close()
		return
	}
	wsConn := protocol.NewWSConn(ws)
	defer wsConn.Close()
	defer tcpConn.Close()

	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(tcpConn, wsConn)
		if tc, ok := tcpConn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(wsConn, tcpConn)
		done <- struct{}{}
	}()
	<-done
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r.Header.Get("Authorization")) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	clientID := strings.TrimSpace(r.Header.Get("X-Client-ID"))
	if clientID == "" {
		http.Error(w, "missing X-Client-ID", http.StatusBadRequest)
		return
	}
	if s.registry.IsBlocked(clientID) {
		http.Error(w, "client blocked", http.StatusForbidden)
		return
	}

	hostname := strings.TrimSpace(r.Header.Get("X-Hostname"))
	username := strings.TrimSpace(r.Header.Get("X-Username"))
	remoteIP := clientIP(r)

	ws, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ws upgrade failed from %s: %v", remoteIP, err)
		return
	}

	cfg := yamux.DefaultConfig()
	cfg.KeepAliveInterval = 20 * time.Second
	cfg.ConnectionWriteTimeout = 10 * time.Second
	cfg.EnableKeepAlive = true

	sess, err := yamux.Client(protocol.NewWSConn(ws), cfg)
	if err != nil {
		log.Printf("yamux client init failed for %s: %v", clientID, err)
		_ = ws.Close()
		return
	}

	assignedName := s.registry.Register(clientID, hostname, username, remoteIP, sess)
	log.Printf("client connected: name=%s id=%s user=%s ip=%s", assignedName, clientID, username, remoteIP)

	<-sess.CloseChan()
	info, removed := s.registry.Unregister(clientID, sess)
	log.Printf("client disconnected: name=%s id=%s", assignedName, clientID)

	if removed && info.Important {
		go s.watchImportantOffline(clientID, info.Name)
	}
}

func (s *Server) watchImportantOffline(clientID, name string) {
	time.Sleep(2 * time.Minute)
	if _, _, online := s.registry.Lookup(clientID); online {
		return
	}
	s.registry.AddAudit("IMPORTANT_OFFLINE", name, "", "offline > 2m")
	if s.cfg.TelegramBotToken == "" || s.cfg.TelegramChatID == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{
		"chat_id": s.cfg.TelegramChatID,
		"text":    fmt.Sprintf("⚠️ Важный ПК %s офлайн более 2 минут.", name),
	})
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Post(
		fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", s.cfg.TelegramBotToken),
		"application/json",
		bytes.NewReader(body),
	)
	if err == nil {
		_ = resp.Body.Close()
	}
}

func (s *Server) handleClients(w http.ResponseWriter, r *http.Request) {
	clients := s.sortedClients()

	if r.URL.Query().Get("format") == "text" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if len(clients) == 0 {
			_, _ = fmt.Fprintln(w, "No clients registered.")
			return
		}
		_, _ = fmt.Fprintf(w, "%-9s %-24s %-16s %-18s %-20s\n", "STATUS", "NAME", "USER", "REMOTE_IP", "SSH_COMMAND")
		for _, c := range clients {
			st := "OFFLINE"
			if c.Online {
				st = "ONLINE"
			}
			_, _ = fmt.Fprintf(w, "%-9s %-24s %-16s %-18s ssh win-%s\n", st, c.Name, c.Username, c.RemoteIP, c.Name)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(clients)
}

func (s *Server) handleInternalSSHRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID        string `json:"id"`
		Hostname  string `json:"hostname"`
		Username  string `json:"username"`
		RemoteIP  string `json:"remote_ip"`
		LocalPort int    `json:"local_port"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.ID == "" || req.LocalPort <= 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if s.registry.IsBlocked(req.ID) {
		http.Error(w, "blocked", http.StatusForbidden)
		return
	}
	if !checkSSHBanner(req.LocalPort) {
		s.registry.UnregisterSSH(req.ID, req.LocalPort)
		http.Error(w, "ssh banner timeout", http.StatusBadGateway)
		return
	}
	name := s.registry.RegisterSSH(req.ID, req.Hostname, req.Username, req.RemoteIP, req.LocalPort)
	log.Printf("openssh client connected: name=%s id=%s port=%d ip=%s", name, req.ID, req.LocalPort, req.RemoteIP)
	w.WriteHeader(http.StatusNoContent)
}

func checkSSHBanner(port int) bool {
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 16)
	n, err := conn.Read(buf)
	return err == nil && n >= 4 && strings.HasPrefix(string(buf[:n]), "SSH-")
}

func (s *Server) handleInternalSSHUnregister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID        string `json:"id"`
		LocalPort int    `json:"local_port"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if info, ok := s.registry.UnregisterSSH(req.ID, req.LocalPort); ok {
		log.Printf("openssh client disconnected: name=%s id=%s", info.Name, req.ID)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("target")
	if target == "" {
		http.Error(w, "missing target", http.StatusBadRequest)
		return
	}

	stream, info, err := s.dialClientStream(target)
	if err != nil {
		http.Error(w, fmt.Sprintf("open stream to %s failed: %v", target, err), http.StatusBadGateway)
		return
	}
	defer stream.Close()

	s.registry.AddAudit("SSH_CONNECT", info.Name, clientIP(r), "")

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "hijacking not supported", http.StatusInternalServerError)
		return
	}
	conn, brw, err := hijacker.Hijack()
	if err != nil {
		http.Error(w, fmt.Sprintf("hijack failed: %v", err), http.StatusInternalServerError)
		return
	}
	defer conn.Close()

	_, _ = brw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
	_ = brw.Flush()

	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(stream, brw)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(conn, stream)
		done <- struct{}{}
	}()
	<-done
}

func (s *Server) authorized(header string) bool {
	if s.cfg.EnrollToken == "" {
		return false
	}
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got := strings.TrimPrefix(header, prefix)
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.EnrollToken)) == 1
}
