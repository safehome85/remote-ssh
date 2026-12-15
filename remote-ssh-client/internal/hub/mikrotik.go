package hub

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	wgMikroTikConf = "/etc/wireguard/wg-mikrotik.conf"
	wgMikroTikPub  = "/etc/wireguard/mikrotik_server.pub"
	wgMikroTikIface = "wg-mikrotik"
)

var wgMu sync.Mutex

type rscEntry struct {
	token     string
	script    string
	expiresAt time.Time
}

type mikroTikRSCStore struct {
	mu    sync.Mutex
	items map[string]rscEntry
}

func newMikroTikRSCStore() *mikroTikRSCStore {
	return &mikroTikRSCStore{items: make(map[string]rscEntry)}
}

func (st *mikroTikRSCStore) put(id, script string) string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	tok := hex.EncodeToString(b[:])
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	for k, v := range st.items {
		if now.After(v.expiresAt) {
			delete(st.items, k)
		}
	}
	st.items[id] = rscEntry{token: tok, script: script, expiresAt: now.Add(30 * time.Minute)}
	return tok
}

func (st *mikroTikRSCStore) get(id, tok string) (string, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	e, ok := st.items[id]
	if !ok || time.Now().After(e.expiresAt) || e.token != tok {
		return "", false
	}
	return e.script, true
}

func (s *Server) handleDownloadMikroTikRSC(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/download/mikrotik/")
	id = strings.TrimSuffix(id, ".rsc")
	tok := r.URL.Query().Get("t")
	if id == "" || tok == "" || s.rscStore == nil {
		http.NotFound(w, r)
		return
	}
	script, ok := s.rscStore.get(id, tok)
	if !ok {
		http.Error(w, "script expired or invalid token", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.rsc", id))
	_, _ = io.WriteString(w, script)
}

func (s *Server) execMikroTikSSH(targetOrID, command string) (string, ClientInfo, error) {
	client, info, err := s.dialClientSSH(targetOrID)
	if err != nil {
		return "", info, err
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return "", info, err
	}
	defer sess.Close()

	out, err := sess.CombinedOutput(command)
	return strings.TrimSpace(string(out)), info, err
}

func (s *Server) pollMikroTikMetrics(id string) {
	start := time.Now()
	script := `/system resource print without-paging; :put "===MK==="; :do { :local gw [/ip route get [find dst-address="0.0.0.0/0" active=yes] gateway]; :if ([:len $gw] > 0) do={ :local wanIf ""; :do { :set wanIf [:tostr [/ip route get [find dst-address="0.0.0.0/0" active=yes] immediate-gw]]; } on-error={}; :local idx [:find $wanIf "%"]; :if ([:typeof $idx] = "num") do={ :set wanIf [:pick $wanIf ($idx+1) [:len $wanIf]]; }; :if ([:len $wanIf] = 0) do={ :foreach i in=[/interface find running=yes type!="bridge" type!="wg" type!="ovpn-in" name!="wg-support" name!="ovpn-support"] do={ :if ([:len $wanIf] = 0) do={ :set wanIf [/interface get $i name]; } } }; :put ("wan_if=" . $wanIf); :do { :local wip [/ip address get [find interface=$wanIf] address]; :put ("wan_ip=" . [:pick $wip 0 [:find $wip "/"]]); } on-error={}; :do { /interface monitor-traffic $wanIf once do={ :put ("wan_rx=" . $"rx-bits-per-second"); :put ("wan_tx=" . $"tx-bits-per-second"); } } on-error={} } } on-error={}; :do { :put ("dhcp_cnt=" . [:len [/ip dhcp-server lease find]]); } on-error={}; :do { :put ("wifi_cnt=" . [:len [/interface wireless registration-table find]]); } on-error={ :do { :put ("wifi_cnt=" . [:len [/interface wifi registration-table find]]); } on-error={} }; :do { :local rtt 0; :local ok [/ping 1.1.1.1 count=2 as-value]; :foreach p in=$ok do={ :if (($p->"status")=nil) do={ :set rtt ($rtt + ($p->"time")); } }; :put ("inet_ping=" . $rtt); } on-error={}`
	out, _, err := s.execMikroTikSSH(id, script)
	if err != nil || out == "" {
		return
	}
	ms := float64(int(time.Since(start).Seconds()*10000)) / 10
	parts := strings.SplitN(out, "===MK===", 2)
	tel := parseRouterOSResource(parts[0])
	tel.LatencyMs = ms
	if len(parts) == 2 {
		parseMikroTikExtra(parts[1], &tel)
	}
	s.registry.UpdateTelemetry(id, tel)
}

func parseMikroTikExtra(extra string, tel *Telemetry) {
	for _, line := range strings.Split(extra, "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "wan_ip":
			if v != "" {
				tel.WANIP = v
			}
		case "wan_rx":
			if n, err := strconv.ParseUint(v, 10, 64); err == nil {
				tel.WANRxBps = n
			}
		case "wan_tx":
			if n, err := strconv.ParseUint(v, 10, 64); err == nil {
				tel.WANTxBps = n
			}
		case "dhcp_cnt":
			if n, err := strconv.Atoi(v); err == nil {
				tel.DHCPCount = n
			}
		case "wifi_cnt":
			if n, err := strconv.Atoi(v); err == nil {
				tel.WifiCount = n
			}
		case "inet_ping":
			// RouterOS ping time is like "00:00:00.024" or milliseconds
			if strings.Contains(v, ".") {
				if idx := strings.LastIndex(v, ":"); idx >= 0 {
					if f, err := strconv.ParseFloat(v[idx+1:], 64); err == nil {
						tel.InetPingMs = float64(int((f/2)*10000)) / 10
					}
				}
			}
		}
	}
}

var (
	reROSKeyVal = regexp.MustCompile(`(?m)^\s*([a-z0-9-]+):\s*(.+?)\s*$`)
	reROSUp     = regexp.MustCompile(`(?:(\d+)w)?(?:(\d+)d)?(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?`)
)

func parseRouterOSResource(out string) Telemetry {
	kv := make(map[string]string)
	for _, m := range reROSKeyVal.FindAllStringSubmatch(out, -1) {
		kv[m[1]] = strings.TrimSpace(m[2])
	}
	tel := Telemetry{
		AgentVersion: "mikrotik",
	}
	if v := kv["board-name"]; v != "" {
		tel.BoardName = v
	}
	if v := kv["version"]; v != "" {
		tel.OSVersion = "RouterOS " + v
	}
	if v := kv["cpu-load"]; v != "" {
		v = strings.TrimSuffix(v, "%")
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			tel.CPUPercent = f
		}
	}
	totalMem := parseROSBytes(kv["total-memory"])
	freeMem := parseROSBytes(kv["free-memory"])
	if totalMem > 0 && freeMem >= 0 {
		tel.RAMPercent = float64(int(((totalMem-freeMem)/totalMem)*1000)) / 10
	}
	freeHDD := parseROSBytes(kv["free-hdd-space"])
	if freeHDD > 0 {
		tel.DiskFreeGB = float64(int((freeHDD/(1024*1024*1024))*100)) / 100
	}
	if up := kv["uptime"]; up != "" {
		tel.UptimeSec = parseROSUptime(up)
	}
	return tel
}

func parseROSBytes(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "GiB"):
		mult = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "GiB")
	case strings.HasSuffix(s, "MiB"):
		mult = 1024 * 1024
		s = strings.TrimSuffix(s, "MiB")
	case strings.HasSuffix(s, "KiB"):
		mult = 1024
		s = strings.TrimSuffix(s, "KiB")
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	}
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f * mult
}

func parseROSUptime(s string) uint64 {
	m := reROSUp.FindStringSubmatch(strings.TrimSpace(s))
	if len(m) < 6 {
		return 0
	}
	val := func(i int) uint64 {
		n, _ := strconv.ParseUint(m[i], 10, 64)
		return n
	}
	return val(1)*7*86400 + val(2)*86400 + val(3)*3600 + val(4)*60 + val(5)
}

func (s *Server) handleMikroTikCheckin(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	tok := r.FormValue("token")
	if tok == "" {
		tok = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	if s.cfg.EnrollToken == "" || tok != s.cfg.EnrollToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	id := strings.TrimSpace(r.FormValue("id"))
	if id == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	if s.registry.IsBlocked(id) {
		http.Error(w, "blocked", http.StatusForbidden)
		return
	}

	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		name = "MikroTik-" + id
	}
	vpnIP := strings.TrimSpace(r.FormValue("vpn_ip"))
	rip := clientIP(r)
	if vpnIP == "" && (strings.HasPrefix(rip, "10.99.") || strings.HasPrefix(rip, "10.")) {
		vpnIP = rip
	}
	if vpnIP == "" {
		http.Error(w, "vpn_ip is required", http.StatusBadRequest)
		return
	}

	user := strings.TrimSpace(r.FormValue("user"))
	if user == "" {
		user = "support"
	}
	ver := strings.TrimSpace(r.FormValue("ver"))
	board := strings.TrimSpace(r.FormValue("board"))
	cpu, _ := strconv.ParseFloat(strings.TrimSuffix(r.FormValue("cpu"), "%"), 64)
	freeMem := parseROSBytes(r.FormValue("free_mem"))
	totalMem := parseROSBytes(r.FormValue("total_mem"))
	var ramPct float64
	if totalMem > 0 && freeMem >= 0 {
		ramPct = float64(int(((totalMem-freeMem)/totalMem)*1000)) / 10
	}
	freeHDD := parseROSBytes(r.FormValue("free_hdd"))
	diskGB := float64(int((freeHDD/(1024*1024*1024))*100)) / 100
	uptimeSec := parseROSUptime(r.FormValue("uptime"))

	osVer := "RouterOS"
	if ver != "" {
		osVer = "RouterOS " + ver
	}
	tel := Telemetry{
		OSVersion:    osVer,
		AgentVersion: "mikrotik",
		CPUPercent:   cpu,
		RAMPercent:   ramPct,
		DiskFreeGB:   diskGB,
		UptimeSec:    uptimeSec,
		NetType:      r.FormValue("vpn_type"),
		UpdatedAt:    time.Now().UTC(),
	}

	assigned := s.registry.RegisterMikroTik(id, name, user, vpnIP, rip, board, ver, tel)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "name": assigned, "vpn_ip": vpnIP})
}

func (s *Server) webSSHPublicKey() (string, error) {
	if s.cfg.WebSSHKeyPath == "" {
		return "", fmt.Errorf("HUB_WEB_SSH_KEY is not configured")
	}
	rawKey, err := os.ReadFile(s.cfg.WebSSHKeyPath)
	if err != nil {
		return "", err
	}
	signer, err := ssh.ParsePrivateKey(rawKey)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), nil
}

func (s *Server) handleDownloadSupportSSHPub(w http.ResponseWriter, r *http.Request) {
	pub, err := s.webSSHPublicKey()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=support-ssh.pub")
	_, _ = io.WriteString(w, pub+"\n")
}

func allocateWireGuardPeer(name string) (privB64, pubB64, clientIP, serverPub string, err error) {
	wgMu.Lock()
	defer wgMu.Unlock()

	srvPubBytes, err := os.ReadFile(wgMikroTikPub)
	if err != nil {
		return "", "", "", "", fmt.Errorf("read %s: %w (is WireGuard configured?)", wgMikroTikPub, err)
	}
	serverPub = strings.TrimSpace(string(srvPubBytes))

	confBytes, err := os.ReadFile(wgMikroTikConf)
	if err != nil {
		return "", "", "", "", fmt.Errorf("read %s: %w", wgMikroTikConf, err)
	}
	confStr := string(confBytes)
	used := map[int]bool{1: true}
	reIP := regexp.MustCompile(`10\.99\.1\.(\d+)`)
	for _, m := range reIP.FindAllStringSubmatch(confStr, -1) {
		if n, convErr := strconv.Atoi(m[1]); convErr == nil {
			used[n] = true
		}
	}
	octet := 0
	for i := 2; i <= 254; i++ {
		if !used[i] {
			octet = i
			break
		}
	}
	if octet == 0 {
		return "", "", "", "", fmt.Errorf("no free WireGuard IPs in 10.99.1.0/24")
	}
	clientIP = fmt.Sprintf("10.99.1.%d", octet)

	privKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", "", "", err
	}
	privB64 = base64.StdEncoding.EncodeToString(privKey.Bytes())
	pubB64 = base64.StdEncoding.EncodeToString(privKey.PublicKey().Bytes())

	if out, cmdErr := exec.Command("wg", "set", wgMikroTikIface, "peer", pubB64, "allowed-ips", clientIP+"/32").CombinedOutput(); cmdErr != nil {
		return "", "", "", "", fmt.Errorf("wg set: %v (%s)", cmdErr, strings.TrimSpace(string(out)))
	}

	peerBlock := fmt.Sprintf("\n# %s\n[Peer]\nPublicKey = %s\nAllowedIPs = %s/32\n", name, pubB64, clientIP)
	f, err := os.OpenFile(wgMikroTikConf, os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return "", "", "", "", err
	}
	_, werr := f.WriteString(peerBlock)
	_ = f.Close()
	if werr != nil {
		return "", "", "", "", werr
	}
	return privB64, pubB64, clientIP, serverPub, nil
}

func (s *Server) handleAPIMikroTikProvision(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		Name       string `json:"name"`
		ROSVersion string `json:"ros_version"`
		Endpoint   string `json:"endpoint"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	rosVer := strings.ToLower(strings.TrimSpace(req.ROSVersion))
	if rosVer != "v6" {
		rosVer = "v7"
	}
	host := strings.TrimSpace(req.Endpoint)
	if host == "" {
		host = r.Header.Get("X-Forwarded-Host")
		if host == "" {
			host = r.Host
		}
		if idx := strings.Index(host, ":"); idx >= 0 {
			host = host[:idx]
		}
	}
	if host == "" || host == "127.0.0.1" {
		if envHost := strings.TrimSpace(os.Getenv("HUB_PUBLIC_HOST")); envHost != "" {
			host = envHost
		} else {
			host = "support.example.com"
		}
	}

	var rb [8]byte
	_, _ = rand.Read(rb[:])
	routerID := "mk-" + hex.EncodeToString(rb[:6])
	sshPass := hex.EncodeToString(rb[:]) + "A1!"
	cleanName := sanitizeName(req.Name)
	if cleanName == "" {
		cleanName = routerID
	}

	var rsc strings.Builder
	rsc.WriteString("# Support Hub MikroTik Provisioning (" + rosVer + ")\n")
	rsc.WriteString("# ID: " + routerID + "\n")
	if req.Name != "" {
		rsc.WriteString(fmt.Sprintf(":do { /system identity set name=\"%s\" } on-error={}\n", strings.ReplaceAll(req.Name, `"`, "")))
	}
	rsc.WriteString(fmt.Sprintf(":do { /user add name=support group=full password=\"%s\" } on-error={ /user set [find name=support] password=\"%s\" }\n", sshPass, sshPass))
	rsc.WriteString(fmt.Sprintf("/tool fetch url=\"https://%s/download/support-ssh.pub\" dst-path=support-ssh.pub\n", host))
	rsc.WriteString(":delay 1s\n")
	rsc.WriteString(":do { /user ssh-keys import public-key-file=support-ssh.pub user=support } on-error={}\n")
	rsc.WriteString("/ip service set ssh disabled=no\n")
	rsc.WriteString(":do { /ip ssh set forwarding-enabled=both } on-error={}\n")

	vpnHost := "ssh." + host
	if strings.HasPrefix(host, "ssh.") || net.ParseIP(host) != nil {
		vpnHost = host
	}
	escapedName := url.QueryEscape(cleanName)
	var vpnIP string
	if rosVer == "v7" {
		privB64, _, allocIP, srvPub, err := allocateWireGuardPeer(cleanName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		vpnIP = allocIP
		rsc.WriteString(":do { /interface wireguard remove [find name=wg-support] } on-error={}\n")
		rsc.WriteString(fmt.Sprintf("/interface wireguard add name=wg-support listen-port=13231 private-key=\"%s\"\n", privB64))
		rsc.WriteString(fmt.Sprintf("/interface wireguard peers add interface=wg-support public-key=\"%s\" endpoint-address=%s endpoint-port=51820 allowed-address=10.99.1.0/24 persistent-keepalive=25s\n", srvPub, vpnHost))
		rsc.WriteString(":do { /ip address remove [find interface=wg-support] } on-error={}\n")
		rsc.WriteString(fmt.Sprintf("/ip address add address=%s/24 interface=wg-support\n", vpnIP))
		rsc.WriteString(":do { /ip firewall filter remove [find comment=\"SupportHub SSH\"] } on-error={}\n")
		rsc.WriteString("/ip firewall filter add chain=input in-interface=wg-support protocol=tcp dst-port=22 action=accept place-before=0 comment=\"SupportHub SSH\"\n")
		rsc.WriteString(":do { /system script remove [find name=support-hub-checkin] } on-error={}\n")
		rsc.WriteString(":do { /system scheduler remove [find name=support-hub-checkin] } on-error={}\n")
		rsc.WriteString(fmt.Sprintf(`/system script add name=support-hub-checkin source=":local ver [/system resource get version]; :local brd [/system resource get board-name]; :local cpu [/system resource get cpu-load]; :local fm [/system resource get free-memory]; :local tm [/system resource get total-memory]; :local fh [/system resource get free-hdd-space]; :local up [/system resource get uptime]; /tool fetch url=\"https://%s/mikrotik/checkin?token=%s&id=%s&name=%s&vpn_ip=%s&vpn_type=WireGuard\" http-method=post http-data=(\"ver=\" . \$ver . \"&board=\" . \$brd . \"&cpu=\" . \$cpu . \"&free_mem=\" . \$fm . \"&total_mem=\" . \$tm . \"&free_hdd=\" . \$fh . \"&uptime=\" . \$up) keep-result=no"`+"\n", host, s.cfg.EnrollToken, routerID, escapedName, vpnIP))
		rsc.WriteString("/system scheduler add name=support-hub-checkin interval=45s on-event=\"/system script run support-hub-checkin\"\n")
		rsc.WriteString(":delay 2s\n/system script run support-hub-checkin\n")
	} else {
		rsc.WriteString(":do { /interface ovpn-client remove [find name=ovpn-support] } on-error={}\n")
		rsc.WriteString(fmt.Sprintf("/interface ovpn-client add name=ovpn-support connect-to=%s port=1194 mode=ip user=\"%s\" password=\"%s\" auth=sha256 cipher=aes256 add-default-route=no disabled=no\n", vpnHost, routerID, s.cfg.EnrollToken))
		rsc.WriteString(":do { /ip firewall filter remove [find comment=\"SupportHub SSH\"] } on-error={}\n")
		rsc.WriteString("/ip firewall filter add chain=input in-interface=ovpn-support protocol=tcp dst-port=22 action=accept place-before=0 comment=\"SupportHub SSH\"\n")
		rsc.WriteString(":do { /system script remove [find name=support-hub-checkin] } on-error={}\n")
		rsc.WriteString(":do { /system scheduler remove [find name=support-hub-checkin] } on-error={}\n")
		rsc.WriteString(fmt.Sprintf(`/system script add name=support-hub-checkin source=":local ver [/system resource get version]; :local brd [/system resource get board-name]; :local cpu [/system resource get cpu-load]; :local fm [/system resource get free-memory]; :local tm [/system resource get total-memory]; :local fh [/system resource get free-hdd-space]; :local up [/system resource get uptime]; :local vip [/ip address get [find interface=ovpn-support] address]; :set vip [:pick \$vip 0 [:find \$vip \"/\"]]; /tool fetch url=\"https://%s/mikrotik/checkin?token=%s&id=%s&name=%s&vpn_type=OpenVPN&vpn_ip=\" . \$vip http-method=post http-data=(\"ver=\" . \$ver . \"&board=\" . \$brd . \"&cpu=\" . \$cpu . \"&free_mem=\" . \$fm . \"&total_mem=\" . \$tm . \"&free_hdd=\" . \$fh . \"&uptime=\" . \$up) keep-result=no"`+"\n", host, s.cfg.EnrollToken, routerID, escapedName))
		rsc.WriteString("/system scheduler add name=support-hub-checkin interval=45s on-event=\"/system script run support-hub-checkin\"\n")
		rsc.WriteString(":delay 4s\n/system script run support-hub-checkin\n")
	}

	scriptStr := rsc.String()
	dlTok := ""
	if s.rscStore != nil {
		dlTok = s.rscStore.put(routerID, scriptStr)
	}
	installCmd := fmt.Sprintf(`/tool fetch url="https://%s/download/mikrotik/%s.rsc?t=%s" dst-path=%s.rsc; :delay 1s; /import %s.rsc`, host, routerID, dlTok, routerID, routerID)

	s.registry.AddAudit("MIKROTIK_PROVISION", cleanName, clientIP(r), rosVer+" "+vpnIP)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"id":          routerID,
		"ros_version": rosVer,
		"vpn_ip":      vpnIP,
		"install_cmd": installCmd,
		"script":      scriptStr,
	})
}

func (s *Server) handleAPIMikroTikAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	var cmd string
	switch req.Action {
	case "export":
		cmd = "/export terse"
	case "interfaces":
		cmd = "/interface print without-paging"
	case "leases":
		cmd = "/ip dhcp-server lease print without-paging"
	case "routes":
		cmd = "/ip route print without-paging"
	case "logs":
		cmd = "/log print without-paging"
	case "reboot":
		cmd = "/system reboot"
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	out, info, err := s.execMikroTikSSH(req.ID, cmd)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("MIKROTIK_"+strings.ToUpper(req.Action), info.Name, clientIP(r), "")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}
