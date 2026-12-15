package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var reROSField = regexp.MustCompile(`([a-z0-9-]+)=("[^"]*"|\S+)`)

// parseROSDetailBlocks parses RouterOS `print detail without-paging` output into key-value maps.
func parseROSDetailBlocks(out string) []map[string]string {
	var items []map[string]string
	var cur strings.Builder
	flush := func() {
		s := strings.TrimSpace(cur.String())
		cur.Reset()
		if s == "" {
			return
		}
		m := make(map[string]string)
		// Extract leading index and flags, e.g. " 0  R ;;; comment" or " 0 X "
		lines := strings.Split(s, "\n")
		first := strings.TrimSpace(lines[0])
		if fields := strings.Fields(first); len(fields) > 0 {
			if _, err := strconv.Atoi(fields[0]); err == nil {
				m["_idx"] = fields[0]
				if len(fields) > 1 && !strings.Contains(fields[1], "=") && fields[1] != ";;;" {
					m["_flags"] = fields[1]
				}
			}
		}
		if idx := strings.Index(s, ";;;"); idx >= 0 {
			rest := s[idx+3:]
			if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
				m["_comment"] = strings.TrimSpace(rest[:nl])
			} else {
				m["_comment"] = strings.TrimSpace(rest)
			}
		}
		joined := strings.Join(lines, " ")
		for _, match := range reROSField.FindAllStringSubmatch(joined, -1) {
			val := strings.Trim(match[2], `"`)
			m[match[1]] = val
		}
		if len(m) > 0 {
			items = append(items, m)
		}
	}

	for _, rawLine := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			flush()
			continue
		}
		if strings.HasPrefix(trimmed, "Flags:") {
			continue
		}
		// New record starts with an integer index at the beginning of the line
		fields := strings.Fields(trimmed)
		if len(fields) > 0 {
			if _, err := strconv.Atoi(fields[0]); err == nil && !strings.HasPrefix(rawLine, "     ") {
				flush()
			}
		}
		if cur.Len() > 0 {
			cur.WriteByte('\n')
		}
		cur.WriteString(rawLine)
	}
	flush()
	return items
}

func (s *Server) handleAPIMikroTikOverview(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	if r.URL.Query().Get("refresh") == "1" {
		s.pollMikroTikMetrics(id)
	}
	_, _, info, ok := s.registry.LookupTarget(id)
	if !ok {
		// Still return stored info if offline
		for _, c := range s.registry.List() {
			if c.ID == id {
				info = c
				ok = true
				break
			}
		}
	}
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(info)
}

func (s *Server) handleAPIMikroTikInterfaces(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	out, _, err := s.execMikroTikSSH(id, "/interface print detail without-paging\n:put \"===IP===\"\n/ip address print detail without-paging")
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	parts := strings.SplitN(out, "===IP===", 2)
	ifaces := parseROSDetailBlocks(parts[0])
	ipMap := make(map[string]string)
	if len(parts) == 2 {
		for _, a := range parseROSDetailBlocks(parts[1]) {
			if ifn := a["interface"]; ifn != "" && a["address"] != "" {
				if ipMap[ifn] != "" {
					ipMap[ifn] += ", " + a["address"]
				} else {
					ipMap[ifn] = a["address"]
				}
			}
		}
	}
	type ifaceDTO struct {
		Name     string `json:"name"`
		Type     string `json:"type"`
		MAC      string `json:"mac"`
		MTU      string `json:"mtu"`
		IP       string `json:"ip"`
		Running  bool   `json:"running"`
		Disabled bool   `json:"disabled"`
		RxByte   uint64 `json:"rx_byte"`
		TxByte   uint64 `json:"tx_byte"`
		Comment  string `json:"comment"`
	}
	res := make([]ifaceDTO, 0, len(ifaces))
	for _, m := range ifaces {
		name := m["name"]
		if name == "" {
			continue
		}
		flags := m["_flags"]
		rx, _ := strconv.ParseUint(strings.ReplaceAll(m["rx-byte"], " ", ""), 10, 64)
		tx, _ := strconv.ParseUint(strings.ReplaceAll(m["tx-byte"], " ", ""), 10, 64)
		res = append(res, ifaceDTO{
			Name:     name,
			Type:     m["type"],
			MAC:      m["mac-address"],
			MTU:      m["mtu"],
			IP:       ipMap[name],
			Running:  strings.Contains(flags, "R") || m["running"] == "true",
			Disabled: strings.Contains(flags, "X") || m["disabled"] == "true",
			RxByte:   rx,
			TxByte:   tx,
			Comment:  m["_comment"],
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleAPIMikroTikInterfaceAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Name == "" {
		http.Error(w, "id and name are required", http.StatusBadRequest)
		return
	}
	if req.Action == "disable" && (req.Name == "wg-support" || req.Name == "ovpn-support") {
		http.Error(w, "Нельзя отключить активный VPN-интерфейс управления", http.StatusForbidden)
		return
	}
	safeName := strings.ReplaceAll(req.Name, `"`, "")
	var cmd string
	switch req.Action {
	case "enable":
		cmd = fmt.Sprintf(`/interface enable [find name="%s"]`, safeName)
	case "disable":
		cmd = fmt.Sprintf(`/interface disable [find name="%s"]`, safeName)
	case "reset-counters":
		cmd = fmt.Sprintf(`/interface reset-counters [find name="%s"]`, safeName)
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	out, info, err := s.execMikroTikSSH(req.ID, cmd)
	if err != nil {
		http.Error(w, err.Error()+" "+out, http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("MK_IFACE_"+strings.ToUpper(req.Action), info.Name, clientIP(r), safeName)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAPIMikroTikClients(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `/ip dhcp-server lease print detail without-paging
:put "===ARP==="
/ip arp print detail without-paging
:put "===WIFI==="
:do { /interface wireless registration-table print detail without-paging } on-error={ :do { /interface wifi registration-table print detail without-paging } on-error={} }
:put "===QUEUES==="
/queue simple print detail without-paging
:put "===BLOCKS==="
/ip firewall filter print detail without-paging where comment~"SupportHub-Block"`
	out, _, err := s.execMikroTikSSH(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}

	sections := strings.Split(out, "===ARP===")
	leaseStr := sections[0]
	var arpStr, wifiStr, queueStr, blockStr string
	if len(sections) > 1 {
		p2 := strings.SplitN(sections[1], "===WIFI===", 2)
		arpStr = p2[0]
		if len(p2) > 1 {
			p3 := strings.SplitN(p2[1], "===QUEUES===", 2)
			wifiStr = p3[0]
			if len(p3) > 1 {
				p4 := strings.SplitN(p3[1], "===BLOCKS===", 2)
				queueStr = p4[0]
				if len(p4) > 1 {
					blockStr = p4[1]
				}
			}
		}
	}

	type mkClientDTO struct {
		IP        string `json:"ip"`
		MAC       string `json:"mac"`
		Hostname  string `json:"hostname"`
		Interface string `json:"interface"`
		Status    string `json:"status"`
		Dynamic   bool   `json:"dynamic"`
		Signal    string `json:"signal,omitempty"`
		SSID      string `json:"ssid,omitempty"`
		RateLimit string `json:"rate_limit,omitempty"`
		Blocked   bool   `json:"blocked"`
		Comment   string `json:"comment,omitempty"`
	}

	byMAC := make(map[string]*mkClientDTO)
	var order []string
	upsert := func(mac, ip string) *mkClientDTO {
		key := strings.ToUpper(strings.TrimSpace(mac))
		if key == "" {
			key = ip
		}
		if key == "" {
			return nil
		}
		if c, ok := byMAC[key]; ok {
			if c.IP == "" && ip != "" {
				c.IP = ip
			}
			if c.MAC == "" && mac != "" {
				c.MAC = strings.ToUpper(mac)
			}
			return c
		}
		c := &mkClientDTO{IP: ip, MAC: strings.ToUpper(mac)}
		byMAC[key] = c
		order = append(order, key)
		return c
	}

	for _, l := range parseROSDetailBlocks(leaseStr) {
		c := upsert(l["mac-address"], l["address"])
		if c == nil {
			continue
		}
		if l["host-name"] != "" {
			c.Hostname = l["host-name"]
		}
		if l["status"] != "" {
			c.Status = l["status"]
		}
		c.Dynamic = strings.Contains(l["_flags"], "D") || l["dynamic"] == "true"
		if l["_comment"] != "" {
			c.Comment = l["_comment"]
		}
	}
	for _, a := range parseROSDetailBlocks(arpStr) {
		c := upsert(a["mac-address"], a["address"])
		if c == nil {
			continue
		}
		if c.Interface == "" {
			c.Interface = a["interface"]
		}
		if c.Status == "" {
			c.Status = "arp"
		}
	}
	for _, wItem := range parseROSDetailBlocks(wifiStr) {
		c := upsert(wItem["mac-address"], "")
		if c == nil {
			continue
		}
		if wItem["interface"] != "" {
			c.Interface = wItem["interface"]
		}
		if wItem["signal-strength"] != "" {
			c.Signal = wItem["signal-strength"]
		} else if wItem["signal"] != "" {
			c.Signal = wItem["signal"]
		}
		c.SSID = wItem["ssid"]
	}

	queueByIP := make(map[string]string)
	for _, q := range parseROSDetailBlocks(queueStr) {
		tgt := strings.TrimSuffix(q["target"], "/32")
		if tgt != "" && q["max-limit"] != "" {
			queueByIP[tgt] = q["max-limit"]
		}
	}
	blockedMAC := make(map[string]bool)
	blockedIP := make(map[string]bool)
	for _, b := range parseROSDetailBlocks(blockStr) {
		if strings.Contains(b["_flags"], "X") {
			continue
		}
		if b["src-mac-address"] != "" {
			blockedMAC[strings.ToUpper(b["src-mac-address"])] = true
		}
		if b["src-address"] != "" {
			blockedIP[strings.TrimSuffix(b["src-address"], "/32")] = true
		}
	}

	res := make([]mkClientDTO, 0, len(order))
	for _, k := range order {
		c := byMAC[k]
		if lim, ok := queueByIP[c.IP]; ok {
			c.RateLimit = lim
		}
		if blockedMAC[c.MAC] || blockedIP[c.IP] {
			c.Blocked = true
		}
		res = append(res, *c)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleAPIMikroTikClientAction(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Action string `json:"action"`
		IP     string `json:"ip"`
		MAC    string `json:"mac"`
		Limit  string `json:"limit"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	safeMAC := strings.ReplaceAll(req.MAC, `"`, "")
	safeIP := strings.ReplaceAll(req.IP, `"`, "")
	var cmd string
	switch req.Action {
	case "make_static":
		cmd = fmt.Sprintf(`/ip dhcp-server lease make-static [find mac-address="%s"]`, safeMAC)
	case "wol":
		cmd = fmt.Sprintf(`/tool wol mac="%s"`, safeMAC)
	case "block":
		if safeMAC != "" {
			cmd = fmt.Sprintf(`/ip firewall filter add chain=forward src-mac-address="%s" action=drop place-before=0 comment="SupportHub-Block-%s"`, safeMAC, safeMAC)
		} else {
			cmd = fmt.Sprintf(`/ip firewall filter add chain=forward src-address="%s" action=drop place-before=0 comment="SupportHub-Block-%s"`, safeIP, safeIP)
		}
	case "unblock":
		if safeMAC != "" {
			cmd = fmt.Sprintf(`/ip firewall filter remove [find comment="SupportHub-Block-%s"]`, safeMAC)
		} else {
			cmd = fmt.Sprintf(`/ip firewall filter remove [find comment="SupportHub-Block-%s"]`, safeIP)
		}
	case "limit":
		qName := "SupportHub-" + safeIP
		safeLim := strings.ReplaceAll(strings.TrimSpace(req.Limit), `"`, "")
		if safeLim == "" || safeLim == "0" {
			cmd = fmt.Sprintf(`:do { /queue simple remove [find name="%s"] } on-error={}`, qName)
		} else {
			cmd = fmt.Sprintf(`:do { /queue simple remove [find name="%s"] } on-error={}; /queue simple add name="%s" target="%s/32" max-limit="%s"`, qName, qName, safeIP, safeLim)
		}
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	out, info, err := s.execMikroTikSSH(req.ID, cmd)
	if err != nil {
		http.Error(w, err.Error()+" "+out, http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("MK_CLIENT_"+strings.ToUpper(req.Action), info.Name, clientIP(r), safeIP+" "+safeMAC)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAPIMikroTikWifi(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `:do {
  :put "MODE=wireless"
  /interface wireless print detail without-paging
  :put "===SEC==="
  /interface wireless security-profiles print detail without-paging
} on-error={
  :do {
    :put "MODE=wifi"
    /interface wifi print detail without-paging
    :put "===SEC==="
    /interface wifi security print detail without-paging
  } on-error={}
}`
	out, _, err := s.execMikroTikSSH(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	mode := "wireless"
	if strings.Contains(out, "MODE=wifi") && !strings.Contains(out, "MODE=wireless") {
		mode = "wifi"
	}
	parts := strings.SplitN(out, "===SEC===", 2)
	ifaces := parseROSDetailBlocks(parts[0])
	secMap := make(map[string]map[string]string)
	if len(parts) == 2 {
		for _, sp := range parseROSDetailBlocks(parts[1]) {
			if sp["name"] != "" {
				secMap[sp["name"]] = sp
			}
		}
	}
	type wifiDTO struct {
		Mode     string `json:"mode"`
		Name     string `json:"name"`
		SSID     string `json:"ssid"`
		Profile  string `json:"profile"`
		Password string `json:"password"`
		Band     string `json:"band"`
		Disabled bool   `json:"disabled"`
	}
	var res []wifiDTO
	for _, wIf := range ifaces {
		if wIf["name"] == "" {
			continue
		}
		profName := wIf["security-profile"]
		if profName == "" {
			profName = wIf["security"]
		}
		sp := secMap[profName]
		pass := sp["wpa2-pre-shared-key"]
		if pass == "" {
			pass = sp["passphrase"]
		}
		ssid := wIf["ssid"]
		if ssid == "" {
			ssid = wIf["configuration.ssid"]
		}
		res = append(res, wifiDTO{
			Mode:     mode,
			Name:     wIf["name"],
			SSID:     ssid,
			Profile:  profName,
			Password: pass,
			Band:     wIf["band"],
			Disabled: strings.Contains(wIf["_flags"], "X") || wIf["disabled"] == "true",
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) handleAPIMikroTikWifiUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID       string `json:"id"`
		Mode     string `json:"mode"`
		Name     string `json:"name"`
		Profile  string `json:"profile"`
		SSID     string `json:"ssid"`
		Password string `json:"password"`
		Disabled *bool  `json:"disabled"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Name == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	safe := func(v string) string { return strings.ReplaceAll(v, `"`, "") }
	var cmds []string
	if req.Mode == "wifi" {
		if req.SSID != "" {
			cmds = append(cmds, fmt.Sprintf(`/interface wifi set [find name="%s"] configuration.ssid="%s"`, safe(req.Name), safe(req.SSID)))
		}
		if req.Password != "" {
			cmds = append(cmds, fmt.Sprintf(`/interface wifi set [find name="%s"] security.passphrase="%s"`, safe(req.Name), safe(req.Password)))
		}
		if req.Disabled != nil {
			if *req.Disabled {
				cmds = append(cmds, fmt.Sprintf(`/interface wifi disable [find name="%s"]`, safe(req.Name)))
			} else {
				cmds = append(cmds, fmt.Sprintf(`/interface wifi enable [find name="%s"]`, safe(req.Name)))
			}
		}
	} else {
		if req.SSID != "" {
			cmds = append(cmds, fmt.Sprintf(`/interface wireless set [find name="%s"] ssid="%s"`, safe(req.Name), safe(req.SSID)))
		}
		if req.Password != "" && req.Profile != "" {
			cmds = append(cmds, fmt.Sprintf(`/interface wireless security-profiles set [find name="%s"] wpa2-pre-shared-key="%s" wpa-pre-shared-key="%s"`, safe(req.Profile), safe(req.Password), safe(req.Password)))
		}
		if req.Disabled != nil {
			if *req.Disabled {
				cmds = append(cmds, fmt.Sprintf(`/interface wireless disable [find name="%s"]`, safe(req.Name)))
			} else {
				cmds = append(cmds, fmt.Sprintf(`/interface wireless enable [find name="%s"]`, safe(req.Name)))
			}
		}
	}
	out, info, err := s.execMikroTikSSH(req.ID, strings.Join(cmds, "; "))
	if err != nil {
		http.Error(w, err.Error()+" "+out, http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("MK_WIFI_UPDATE", info.Name, clientIP(r), req.Name)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAPIMikroTikFirewall(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	script := `/ip firewall nat print detail without-paging
:put "===FILTER==="
/ip firewall filter print detail without-paging
:put "===VPN==="
:do { /interface wireguard peers print detail without-paging } on-error={}
:do { /ppp active print detail without-paging } on-error={}`
	out, _, err := s.execMikroTikSSH(id, script)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	p1 := strings.SplitN(out, "===FILTER===", 2)
	natStr := p1[0]
	var filterStr, vpnStr string
	if len(p1) > 1 {
		p2 := strings.SplitN(p1[1], "===VPN===", 2)
		filterStr = p2[0]
		if len(p2) > 1 {
			vpnStr = p2[1]
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"nat":    parseROSDetailBlocks(natStr),
		"filter": parseROSDetailBlocks(filterStr),
		"vpn":    parseROSDetailBlocks(vpnStr),
	})
}

func (s *Server) handleAPIMikroTikFirewallToggle(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID      string `json:"id"`
		Table   string `json:"table"`
		Index   string `json:"index"`
		Disable bool   `json:"disable"`
		Comment string `json:"comment"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Disable && strings.Contains(req.Comment, "SupportHub SSH") {
		http.Error(w, "Нельзя отключить правило SupportHub SSH", http.StatusForbidden)
		return
	}
	if req.Table != "nat" && req.Table != "filter" {
		http.Error(w, "invalid table", http.StatusBadRequest)
		return
	}
	idx, err := strconv.Atoi(req.Index)
	if err != nil || idx < 0 {
		http.Error(w, "invalid index", http.StatusBadRequest)
		return
	}
	verb := "enable"
	if req.Disable {
		verb = "disable"
	}
	cmd := fmt.Sprintf("/ip firewall %s %s %d", req.Table, verb, idx)
	out, info, err := s.execMikroTikSSH(req.ID, cmd)
	if err != nil {
		http.Error(w, err.Error()+" "+out, http.StatusUnprocessableEntity)
		return
	}
	s.registry.AddAudit("MK_FW_"+strings.ToUpper(verb), info.Name, clientIP(r), req.Table+" #"+req.Index)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleAPIMikroTikDiag(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Tool   string `json:"tool"`
		Target string `json:"target"`
		Topic  string `json:"topic"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	safeTarget := strings.ReplaceAll(strings.TrimSpace(req.Target), `"`, "")
	if safeTarget == "" {
		safeTarget = "1.1.1.1"
	}
	var cmd string
	switch req.Tool {
	case "ping":
		cmd = fmt.Sprintf(`/ping "%s" count=4`, safeTarget)
	case "traceroute":
		cmd = fmt.Sprintf(`/tool traceroute "%s" count=1`, safeTarget)
	case "dns":
		cmd = fmt.Sprintf(`:put [:resolve "%s"]`, safeTarget)
	case "logs":
		topic := strings.ReplaceAll(strings.TrimSpace(req.Topic), `"`, "")
		if topic != "" && topic != "all" {
			cmd = fmt.Sprintf(`/log print without-paging where topics~"%s"`, topic)
		} else {
			cmd = `/log print without-paging`
		}
	default:
		http.Error(w, "unknown tool", http.StatusBadRequest)
		return
	}
	out, _, err := s.execMikroTikSSH(req.ID, cmd)
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"output": out})
}

func (s *Server) handleAPIMikroTikBackup(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	btype := r.URL.Query().Get("type")
	if btype == "backup" {
		fname := fmt.Sprintf("supporthub-%d", time.Now().Unix())
		if _, _, err := s.execMikroTikSSH(id, fmt.Sprintf(`/system backup save name="%s"`, fname)); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		sc, cleanup, err := s.dialSFTP(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		defer cleanup()
		f, err := sc.Open("/" + fname + ".backup")
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		defer func() {
			_ = f.Close()
			_ = sc.Remove("/" + fname + ".backup")
		}()
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.backup"`, fname))
		_, _ = io.Copy(w, f)
		return
	}

	out, info, err := s.execMikroTikSSH(id, "/export terse")
	if err != nil && out == "" {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	name := info.Name
	if name == "" {
		name = id
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.rsc"`, name))
	_, _ = io.WriteString(w, out+"\n")
}
