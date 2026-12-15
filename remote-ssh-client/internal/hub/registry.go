package hub

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

// Telemetry holds periodic host metrics reported by the Windows agent.
type Telemetry struct {
	OSVersion    string    `json:"os_version,omitempty"`
	AgentVersion string    `json:"agent_version,omitempty"`
	UptimeSec    uint64    `json:"uptime_sec,omitempty"`
	DiskFreeGB   float64   `json:"disk_free_gb,omitempty"`
	CPUPercent   float64   `json:"cpu_percent,omitempty"`
	RAMPercent   float64   `json:"ram_percent,omitempty"`
	LatencyMs     float64   `json:"latency_ms,omitempty"`
	SpeedMbps     float64   `json:"speed_mbps,omitempty"`
	WifiSSID      string    `json:"wifi_ssid,omitempty"`
	WifiRSSI      int       `json:"wifi_rssi,omitempty"`
	WifiPass      string    `json:"wifi_pass,omitempty"`
	MacAddr       string    `json:"mac_addr,omitempty"`
	ForegroundApp string    `json:"foreground_app,omitempty"`
	NetType       string    `json:"net_type,omitempty"`
	NetMask       string    `json:"net_mask,omitempty"`
	Gateway       string    `json:"gateway,omitempty"`
	DNSServers    string    `json:"dns_servers,omitempty"`
	LinkSpeedMbps int       `json:"link_speed_mbps,omitempty"`
	BoardName     string    `json:"board_name,omitempty"`
	WANIP         string    `json:"wan_ip,omitempty"`
	WANRxBps      uint64    `json:"wan_rx_bps,omitempty"`
	WANTxBps      uint64    `json:"wan_tx_bps,omitempty"`
	InetPingMs    float64   `json:"inet_ping_ms,omitempty"`
	DHCPCount     int       `json:"dhcp_count,omitempty"`
	WifiCount     int       `json:"wifi_count,omitempty"`
	TempC         float64   `json:"temp_c,omitempty"`
	Voltage       float64   `json:"voltage,omitempty"`
	UpdatedAt     time.Time `json:"updated_at,omitempty"`
}

// MetricPoint stores a timestamped sample for 24h charts and availability timeline.
type MetricPoint struct {
	Time       time.Time `json:"time"`
	Online     bool      `json:"online"`
	CPUPercent float64   `json:"cpu_percent,omitempty"`
	RAMPercent float64   `json:"ram_percent,omitempty"`
	LatencyMs  float64   `json:"latency_ms,omitempty"`
	WANRxBps   uint64    `json:"wan_rx_bps,omitempty"`
	WANTxBps   uint64    `json:"wan_tx_bps,omitempty"`
}

// NetAdapterInfo holds Windows network interface configuration.
type NetAdapterInfo struct {
	Name    string `json:"name"`
	IP      string `json:"ip"`
	Mask    string `json:"mask"`
	Gateway string `json:"gateway"`
	DNS     string `json:"dns"`
	MAC     string `json:"mac"`
	DHCP    bool   `json:"dhcp"`
}

// Inventory holds cached hardware and software info for a client.
type Inventory struct {
	CPU             string           `json:"cpu,omitempty"`
	RAMGB           float64          `json:"ram_gb,omitempty"`
	Model           string           `json:"model,omitempty"`
	Serial          string           `json:"serial,omitempty"`
	LocalIPs        string           `json:"local_ips,omitempty"`
	WifiSSID        string           `json:"wifi_ssid,omitempty"`
	WifiPass        string           `json:"wifi_pass,omitempty"`
	WifiProfiles    []WifiProfile    `json:"wifi_profiles,omitempty"`
	NetworkAdapters []NetAdapterInfo `json:"network_adapters,omitempty"`
	Software        []string         `json:"software,omitempty"`
	UpdatedAt       time.Time        `json:"updated_at,omitempty"`
}

// ClientInfo describes a known Windows agent and its current status.
type ClientInfo struct {
	Name        string    `json:"name"`
	ID          string    `json:"id"`
	Platform    string    `json:"platform,omitempty"`
	SSHHost     string    `json:"ssh_host,omitempty"`
	SSHPort     int       `json:"ssh_port,omitempty"`
	Hostname    string    `json:"hostname"`
	Username    string    `json:"username"`
	RemoteIP    string    `json:"remote_ip"`
	Online      bool      `json:"online"`
	Blocked     bool      `json:"blocked,omitempty"`
	Important   bool      `json:"important,omitempty"`
	Group       string    `json:"group,omitempty"`
	Note        string    `json:"note,omitempty"`
	ConnectedAt time.Time `json:"connected_at"`
	LastSeen    time.Time `json:"last_seen"`
	Telemetry   Telemetry     `json:"telemetry,omitempty"`
	Inventory   Inventory     `json:"inventory,omitempty"`
	Metrics     []MetricPoint `json:"metrics,omitempty"`
}

// AuditEvent records a security or connection event.
type AuditEvent struct {
	Time   time.Time `json:"time"`
	Type   string    `json:"type"`
	Target string    `json:"target,omitempty"`
	IP     string    `json:"ip,omitempty"`
	Detail string    `json:"detail,omitempty"`
}

type clientEntry struct {
	info      ClientInfo
	session   *yamux.Session
	localPort int
}

// Registry tracks known clients, their active yamux sessions, and recent audit events.
type Registry struct {
	mu        sync.RWMutex
	byName    map[string]*clientEntry
	byID      map[string]*clientEntry
	audit     []AuditEvent
	statePath string
}

// NewRegistry creates a client registry, optionally loading persisted clients from statePath.
func NewRegistry(statePath ...string) *Registry {
	var sp string
	if len(statePath) > 0 {
		sp = statePath[0]
	}
	r := &Registry{
		byName:    make(map[string]*clientEntry),
		byID:      make(map[string]*clientEntry),
		statePath: sp,
	}
	r.loadState()
	return r
}

// IsBlocked returns true if the client ID is blacklisted.
func (r *Registry) IsBlocked(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if e, ok := r.byID[id]; ok {
		return e.info.Blocked
	}
	return false
}

// RegisterAndroid adds or updates an Android agent connection.
func (r *Registry) RegisterAndroid(id, model, osVersion, agentVersion, localIP, remoteIP string, battery int, diskFreeGB, ramPct float64, wifiSSID string, wifiRSSI int, wifiPass, macAddr, fgApp, netType, netMask, gateway, dns string, linkSpeed int) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var prevGroup, prevNote string
	var prevImp, prevBlocked bool
	var prevMetrics []MetricPoint
	if old, ok := r.byID[id]; ok {
		prevGroup = old.info.Group
		prevNote = old.info.Note
		prevImp = old.info.Important
		prevBlocked = old.info.Blocked
		prevMetrics = old.info.Metrics
	}
	name := r.uniqueNameLocked(id, model)
	if prevGroup == "" && remoteIP != "" {
		prevGroup = r.autoGroupForIPLocked(id, remoteIP)
	}
	userStr := "Android"
	if battery >= 0 {
		userStr = fmt.Sprintf("Батарея %d%%", battery)
	}
	now := time.Now().UTC()
	entry := &clientEntry{
		info: ClientInfo{
			Name:        name,
			ID:          id,
			Platform:    "android",
			Hostname:    model,
			Username:    userStr,
			RemoteIP:    remoteIP,
			Online:      true,
			Blocked:     prevBlocked,
			Important:   prevImp,
			Group:       prevGroup,
			Note:        prevNote,
			ConnectedAt: now,
			LastSeen:    now,
			Telemetry: Telemetry{
				OSVersion:     "Android " + osVersion,
				AgentVersion:  agentVersion,
				DiskFreeGB:    diskFreeGB,
				RAMPercent:    ramPct,
				WifiSSID:      wifiSSID,
				WifiRSSI:      wifiRSSI,
				WifiPass:      wifiPass,
				MacAddr:       macAddr,
				ForegroundApp: fgApp,
				NetType:       netType,
				NetMask:       netMask,
				Gateway:       gateway,
				DNSServers:    dns,
				LinkSpeedMbps: linkSpeed,
				UpdatedAt:     now,
			},
			Inventory: Inventory{
				Model:     model,
				LocalIPs:  localIP,
				UpdatedAt: now,
			},
			Metrics: appendMetricPoint(prevMetrics, MetricPoint{
				Time:       now,
				Online:     true,
				RAMPercent: ramPct,
			}),
		},
	}
	r.byID[id] = entry
	r.addAuditLocked("CLIENT_ONLINE", name, remoteIP, "android")
	r.saveStateLocked()
	return name
}

// UnregisterAndroid marks an Android device offline.
func (r *Registry) UnregisterAndroid(id string) (ClientInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[id]
	if !ok {
		return ClientInfo{}, false
	}
	cur.info.Online = false
	now := time.Now().UTC()
	cur.info.LastSeen = now
	cur.info.Metrics = appendMetricPoint(cur.info.Metrics, MetricPoint{Time: now, Online: false})
	r.addAuditLocked("CLIENT_OFFLINE", cur.info.Name, cur.info.RemoteIP, "android")
	r.saveStateLocked()
	return cur.info, true
}

// RegisterSSH registers a reverse-SSH tunnel client listening on 127.0.0.1:localPort.
func (r *Registry) RegisterSSH(id, hostname, username, remoteIP string, localPort int) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var prevNote, prevGroup string
	var prevImportant bool
	var prevTel Telemetry
	var prevInv Inventory
	var prevMetrics []MetricPoint
	if old, ok := r.byID[id]; ok {
		prevNote = old.info.Note
		prevGroup = old.info.Group
		prevImportant = old.info.Important
		prevTel = old.info.Telemetry
		prevInv = old.info.Inventory
		prevMetrics = old.info.Metrics
		delete(r.byName, strings.ToLower(old.info.Name))
		if old.session != nil {
			_ = old.session.Close()
		}
	}

	name := r.uniqueNameLocked(id, hostname)
	username = normalizeUsername(username)
	if prevGroup == "" && remoteIP != "" {
		prevGroup = r.autoGroupForIPLocked(id, remoteIP)
	}
	now := time.Now().UTC()
	entry := &clientEntry{
		info: ClientInfo{
			Name:        name,
			ID:          id,
			Hostname:    hostname,
			Username:    username,
			RemoteIP:    remoteIP,
			Online:      true,
			Important:   prevImportant,
			Group:       prevGroup,
			Note:        prevNote,
			ConnectedAt: now,
			LastSeen:    now,
			Telemetry:   prevTel,
			Inventory:   prevInv,
			Metrics:     appendMetricPoint(prevMetrics, MetricPoint{Time: now, Online: true, CPUPercent: prevTel.CPUPercent, RAMPercent: prevTel.RAMPercent, LatencyMs: prevTel.LatencyMs}),
		},
		localPort: localPort,
	}
	r.byID[id] = entry
	r.byName[strings.ToLower(name)] = entry
	r.addAuditLocked("CLIENT_ONLINE", name, remoteIP, username+" (openssh)")
	r.saveStateLocked()
	return name
}

func (r *Registry) autoGroupForIPLocked(selfID, remoteIP string) string {
	ipOnly := remoteIP
	if h, _, err := net.SplitHostPort(remoteIP); err == nil {
		ipOnly = h
	}
	if ipOnly == "" || ipOnly == "127.0.0.1" || ipOnly == "::1" {
		return ""
	}
	var sameIPPeers []*clientEntry
	for id, e := range r.byID {
		if id == selfID {
			continue
		}
		eIP := e.info.RemoteIP
		if h, _, err := net.SplitHostPort(eIP); err == nil {
			eIP = h
		}
		if eIP == ipOnly {
			if e.info.Group != "" {
				return e.info.Group
			}
			sameIPPeers = append(sameIPPeers, e)
		}
	}
	if len(sameIPPeers) > 0 {
		grp := "Сеть " + ipOnly
		for _, peer := range sameIPPeers {
			peer.info.Group = grp
		}
		return grp
	}
	return ""
}

// UnregisterSSH marks a reverse-SSH client offline if its localPort still matches.
func (r *Registry) UnregisterSSH(id string, localPort int) (ClientInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cur, ok := r.byID[id]
	if !ok || cur.localPort != localPort || cur.session != nil {
		return ClientInfo{}, false
	}
	cur.localPort = 0
	cur.info.Online = false
	now := time.Now().UTC()
	cur.info.LastSeen = now
	cur.info.Metrics = appendMetricPoint(cur.info.Metrics, MetricPoint{Time: now, Online: false})
	r.addAuditLocked("CLIENT_OFFLINE", cur.info.Name, cur.info.RemoteIP, "")
	r.saveStateLocked()
	return cur.info, true
}

// RegisterMikroTik registers or refreshes a MikroTik router connected over VPN.
func (r *Registry) RegisterMikroTik(id, identity, username, vpnIP, remoteIP, board, version string, tel Telemetry) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var prevGroup, prevNote string
	var prevImp, prevBlocked bool
	var prevMetrics []MetricPoint
	var wasOnline bool
	if old, ok := r.byID[id]; ok {
		prevGroup = old.info.Group
		prevNote = old.info.Note
		prevImp = old.info.Important
		prevBlocked = old.info.Blocked
		prevMetrics = old.info.Metrics
		wasOnline = old.info.Online
		delete(r.byName, strings.ToLower(old.info.Name))
	}

	name := r.uniqueNameLocked(id, identity)
	if prevGroup == "" && remoteIP != "" {
		prevGroup = r.autoGroupForIPLocked(id, remoteIP)
	}
	now := time.Now().UTC()
	tel.UpdatedAt = now
	inv := Inventory{
		Model:     board,
		LocalIPs:  vpnIP,
		UpdatedAt: now,
	}
	if old, ok := r.byID[id]; ok && !old.info.Inventory.UpdatedAt.IsZero() {
		inv = old.info.Inventory
		if board != "" {
			inv.Model = board
		}
		inv.LocalIPs = vpnIP
		inv.UpdatedAt = now
	}
	entry := &clientEntry{
		info: ClientInfo{
			Name:        name,
			ID:          id,
			Platform:    "mikrotik",
			SSHHost:     vpnIP,
			SSHPort:     22,
			Hostname:    identity,
			Username:    username,
			RemoteIP:    remoteIP,
			Online:      true,
			Blocked:     prevBlocked,
			Important:   prevImp,
			Group:       prevGroup,
			Note:        prevNote,
			ConnectedAt: now,
			LastSeen:    now,
			Telemetry:   tel,
			Inventory:   inv,
			Metrics:     appendMetricPoint(prevMetrics, MetricPoint{Time: now, Online: true, CPUPercent: tel.CPUPercent, RAMPercent: tel.RAMPercent, LatencyMs: tel.LatencyMs}),
		},
	}
	if old, ok := r.byID[id]; ok && wasOnline && !old.info.ConnectedAt.IsZero() {
		entry.info.ConnectedAt = old.info.ConnectedAt
	}
	r.byID[id] = entry
	r.byName[strings.ToLower(name)] = entry
	if !wasOnline {
		r.addAuditLocked("CLIENT_ONLINE", name, vpnIP, "mikrotik")
	}
	r.saveStateLocked()
	return name
}

// ExpireStaleMikroTik marks MikroTik routers offline if they haven't checked in within maxAge.
func (r *Registry) ExpireStaleMikroTik(maxAge time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	changed := false
	for _, e := range r.byID {
		if e.info.Platform == "mikrotik" && e.info.Online && now.Sub(e.info.LastSeen) > maxAge {
			e.info.Online = false
			e.info.Metrics = appendMetricPoint(e.info.Metrics, MetricPoint{Time: now, Online: false})
			r.addAuditLocked("CLIENT_OFFLINE", e.info.Name, e.info.SSHHost, "mikrotik timeout")
			changed = true
		}
	}
	if changed {
		r.saveStateLocked()
	}
}

// LookupTarget returns either a yamux session or a local forwarded port for an online client.
func (r *Registry) LookupTarget(target string) (*yamux.Session, int, ClientInfo, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	trimmed := strings.TrimPrefix(strings.TrimSpace(target), "win-")
	if entry, ok := r.byName[strings.ToLower(trimmed)]; ok && entry.info.Online && !entry.info.Blocked {
		if entry.session != nil || entry.localPort > 0 || (entry.info.Platform == "mikrotik" && entry.info.SSHHost != "") {
			return entry.session, entry.localPort, entry.info, true
		}
	}
	if entry, ok := r.byID[trimmed]; ok && entry.info.Online && !entry.info.Blocked {
		if entry.session != nil || entry.localPort > 0 || (entry.info.Platform == "mikrotik" && entry.info.SSHHost != "") {
			return entry.session, entry.localPort, entry.info, true
		}
	}
	return nil, 0, ClientInfo{}, false
}

func (r *Registry) uniqueNameLocked(id, hostname string) string {
	baseName := sanitizeName(hostname)
	if baseName == "" {
		baseName = sanitizeName(id)
	}
	name := baseName
	if existing, exists := r.byName[strings.ToLower(name)]; exists && existing.info.ID != id {
		suffix := id
		if len(suffix) > 4 {
			suffix = suffix[:4]
		}
		name = fmt.Sprintf("%s-%s", baseName, suffix)
	}
	return name
}

// Register adds or updates a client session and returns its assigned unique name.
func (r *Registry) Register(id, hostname, username, remoteIP string, sess *yamux.Session) string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var prevNote, prevGroup string
	var prevImportant bool
	var prevTel Telemetry
	var prevInv Inventory
	var prevMetrics []MetricPoint
	if old, ok := r.byID[id]; ok {
		prevNote = old.info.Note
		prevGroup = old.info.Group
		prevImportant = old.info.Important
		prevTel = old.info.Telemetry
		prevInv = old.info.Inventory
		prevMetrics = old.info.Metrics
		delete(r.byName, strings.ToLower(old.info.Name))
		if old.session != nil && old.session != sess {
			_ = old.session.Close()
		}
	}

	baseName := sanitizeName(hostname)
	if baseName == "" {
		baseName = sanitizeName(id)
	}
	name := baseName
	if existing, exists := r.byName[strings.ToLower(name)]; exists && existing.info.ID != id {
		suffix := id
		if len(suffix) > 4 {
			suffix = suffix[:4]
		}
		name = fmt.Sprintf("%s-%s", baseName, suffix)
	}

	if prevGroup == "" && remoteIP != "" {
		prevGroup = r.autoGroupForIPLocked(id, remoteIP)
	}
	now := time.Now().UTC()
	entry := &clientEntry{
		info: ClientInfo{
			Name:        name,
			ID:          id,
			Hostname:    hostname,
			Username:    username,
			RemoteIP:    remoteIP,
			Online:      true,
			Important:   prevImportant,
			Group:       prevGroup,
			Note:        prevNote,
			ConnectedAt: now,
			LastSeen:    now,
			Telemetry:   prevTel,
			Inventory:   prevInv,
			Metrics:     appendMetricPoint(prevMetrics, MetricPoint{Time: now, Online: true, CPUPercent: prevTel.CPUPercent, RAMPercent: prevTel.RAMPercent}),
		},
		session: sess,
	}
	r.byID[id] = entry
	r.byName[strings.ToLower(name)] = entry
	r.addAuditLocked("CLIENT_ONLINE", name, remoteIP, username)
	r.saveStateLocked()
	return name
}

// Unregister marks the client offline only if its active session matches sess.
// Returns true if the client was marked important.
func (r *Registry) Unregister(id string, sess *yamux.Session) (ClientInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	cur, ok := r.byID[id]
	if !ok || cur.session != sess {
		return ClientInfo{}, false
	}
	cur.session = nil
	cur.info.Online = false
	now := time.Now().UTC()
	cur.info.LastSeen = now
	cur.info.Metrics = appendMetricPoint(cur.info.Metrics, MetricPoint{Time: now, Online: false})
	r.addAuditLocked("CLIENT_OFFLINE", cur.info.Name, cur.info.RemoteIP, "")
	r.saveStateLocked()
	return cur.info, true
}

// UpdateTelemetry updates host metrics for a known client.
func (r *Registry) UpdateTelemetry(id string, tel Telemetry) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[id]
	if !ok {
		return false
	}
	tel.UpdatedAt = time.Now().UTC()
	if tel.LatencyMs == 0 {
		tel.LatencyMs = cur.info.Telemetry.LatencyMs
	}
	if tel.SpeedMbps == 0 {
		tel.SpeedMbps = cur.info.Telemetry.SpeedMbps
	}
	if tel.BoardName == "" {
		tel.BoardName = cur.info.Telemetry.BoardName
	}
	if tel.WANIP == "" {
		tel.WANIP = cur.info.Telemetry.WANIP
	}
	if tel.WANRxBps == 0 && tel.WANTxBps == 0 {
		tel.WANRxBps = cur.info.Telemetry.WANRxBps
		tel.WANTxBps = cur.info.Telemetry.WANTxBps
	}
	if tel.InetPingMs == 0 {
		tel.InetPingMs = cur.info.Telemetry.InetPingMs
	}
	if tel.DHCPCount == 0 {
		tel.DHCPCount = cur.info.Telemetry.DHCPCount
	}
	if tel.WifiCount == 0 {
		tel.WifiCount = cur.info.Telemetry.WifiCount
	}
	cur.info.Telemetry = tel
	cur.info.LastSeen = tel.UpdatedAt
	cur.info.Metrics = appendMetricPoint(cur.info.Metrics, MetricPoint{
		Time:       tel.UpdatedAt,
		Online:     true,
		CPUPercent: tel.CPUPercent,
		RAMPercent: tel.RAMPercent,
		LatencyMs:  tel.LatencyMs,
		WANRxBps:   tel.WANRxBps,
		WANTxBps:   tel.WANTxBps,
	})
	r.saveStateLocked()
	return true
}

// UpdateLatency updates the tunnel RTT latency for a client.
func (r *Registry) UpdateLatency(id string, rttMs float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[id]
	if !ok {
		return
	}
	cur.info.Telemetry.LatencyMs = rttMs
}

// OnlineSessions returns a snapshot of active client IDs and their yamux sessions or local SSH ports.
func (r *Registry) OnlineSessions() []struct {
	ID        string
	Platform  string
	Sess      *yamux.Session
	LocalPort int
} {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []struct {
		ID        string
		Platform  string
		Sess      *yamux.Session
		LocalPort int
	}
	for id, e := range r.byID {
		if e.info.Online && (e.session != nil || e.localPort > 0 || (e.info.Platform == "mikrotik" && e.info.SSHHost != "")) {
			out = append(out, struct {
				ID        string
				Platform  string
				Sess      *yamux.Session
				LocalPort int
			}{ID: id, Platform: e.info.Platform, Sess: e.session, LocalPort: e.localPort})
		}
	}
	return out
}

// GetMetrics returns the 24h metric points for a client.
func (r *Registry) GetMetrics(id string) ([]MetricPoint, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cur, ok := r.byID[id]
	if !ok {
		return nil, false
	}
	out := make([]MetricPoint, len(cur.info.Metrics))
	copy(out, cur.info.Metrics)
	return out, true
}

func appendMetricPoint(pts []MetricPoint, p MetricPoint) []MetricPoint {
	cutoff := p.Time.Add(-24 * time.Hour)
	kept := pts[:0]
	for _, x := range pts {
		if x.Time.After(cutoff) {
			kept = append(kept, x)
		}
	}
	kept = append(kept, p)
	if len(kept) > 1440 {
		kept = kept[len(kept)-1440:]
	}
	return kept
}

// UpdateInventory stores cached hardware/software inventory for a client.
func (r *Registry) UpdateInventory(id string, inv Inventory) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[id]
	if !ok {
		return false
	}
	inv.UpdatedAt = time.Now().UTC()
	cur.info.Inventory = inv
	r.saveStateLocked()
	return true
}

// SetMeta updates the user note, group, and important flag for a client.
func (r *Registry) SetMeta(id, note, group string, important bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[id]
	if !ok {
		return false
	}
	cur.info.Note = strings.TrimSpace(note)
	cur.info.Group = strings.TrimSpace(group)
	cur.info.Important = important
	r.saveStateLocked()
	return true
}

// RenameGroup renames a group across all clients belonging to oldName.
func (r *Registry) RenameGroup(oldName, newName string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	oldName = strings.TrimSpace(oldName)
	newName = strings.TrimSpace(newName)
	count := 0
	for _, entry := range r.byID {
		if strings.EqualFold(entry.info.Group, oldName) {
			entry.info.Group = newName
			count++
		}
	}
	if count > 0 {
		r.saveStateLocked()
	}
	return count
}

// SetBlocked blocks or unblocks a client ID and closes its active session if blocked.
func (r *Registry) SetBlocked(id string, blocked bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[id]
	if !ok {
		return false
	}
	cur.info.Blocked = blocked
	if blocked && cur.session != nil {
		_ = cur.session.Close()
		cur.session = nil
		cur.info.Online = false
	}
	ev := "CLIENT_UNBLOCKED"
	if blocked {
		ev = "CLIENT_BLOCKED"
	}
	r.addAuditLocked(ev, cur.info.Name, cur.info.RemoteIP, id)
	r.saveStateLocked()
	return true
}

// Delete removes an offline client from the registry.
func (r *Registry) Delete(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.byID[id]
	if !ok {
		return false
	}
	if cur.session != nil {
		_ = cur.session.Close()
	}
	delete(r.byID, id)
	delete(r.byName, strings.ToLower(cur.info.Name))
	r.addAuditLocked("CLIENT_DELETED", cur.info.Name, "", id)
	r.saveStateLocked()
	return true
}

// AddAudit records an audit event.
func (r *Registry) AddAudit(typ, target, ip, detail string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addAuditLocked(typ, target, ip, detail)
}

func (r *Registry) addAuditLocked(typ, target, ip, detail string) {
	r.audit = append(r.audit, AuditEvent{
		Time:   time.Now().UTC(),
		Type:   typ,
		Target: target,
		IP:     ip,
		Detail: detail,
	})
	if len(r.audit) > 200 {
		r.audit = r.audit[len(r.audit)-200:]
	}
}

// ListAudit returns recent audit events newest-first.
func (r *Registry) ListAudit() []AuditEvent {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]AuditEvent, len(r.audit))
	for i := range r.audit {
		out[len(r.audit)-1-i] = r.audit[i]
	}
	return out
}

// Lookup finds an online, unblocked client session by name (case-insensitive, optional "win-" prefix) or by ID.
func (r *Registry) Lookup(target string) (*yamux.Session, ClientInfo, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	trimmed := strings.TrimPrefix(strings.TrimSpace(target), "win-")
	if entry, ok := r.byName[strings.ToLower(trimmed)]; ok && entry.info.Online && !entry.info.Blocked && entry.session != nil {
		return entry.session, entry.info, true
	}
	if entry, ok := r.byID[trimmed]; ok && entry.info.Online && !entry.info.Blocked && entry.session != nil {
		return entry.session, entry.info, true
	}
	return nil, ClientInfo{}, false
}

// List returns a snapshot of all known clients (both online and offline).
func (r *Registry) List() []ClientInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]ClientInfo, 0, len(r.byID))
	for _, entry := range r.byID {
		out = append(out, entry.info)
	}
	return out
}

func (r *Registry) loadState() {
	if r.statePath == "" {
		return
	}
	raw, err := os.ReadFile(r.statePath)
	if err != nil {
		return
	}
	var items []ClientInfo
	if err := json.Unmarshal(raw, &items); err != nil {
		return
	}
	for _, item := range items {
		item.Online = false
		entry := &clientEntry{info: item}
		r.byID[item.ID] = entry
		r.byName[strings.ToLower(item.Name)] = entry
	}
}

func (r *Registry) saveStateLocked() {
	if r.statePath == "" {
		return
	}
	items := make([]ClientInfo, 0, len(r.byID))
	for _, entry := range r.byID {
		items = append(items, entry.info)
	}
	raw, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(r.statePath), 0o755)
	_ = os.WriteFile(r.statePath, raw, 0o600)
}

func sanitizeName(raw string) string {
	raw = strings.TrimSpace(raw)
	var b strings.Builder
	for _, ch := range raw {
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' {
			b.WriteRune(ch)
		} else if ch == ' ' {
			b.WriteRune('-')
		}
	}
	return b.String()
}

func normalizeUsername(u string) string {
	u = strings.TrimSpace(u)
	if strings.Contains(u, "РђРґ") || strings.Contains(u, "╨Р╨┤") {
		return "Администратор"
	}
	return u
}
