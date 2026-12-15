package hub

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// WifiProfile represents a Wi-Fi SSID and optional password reported by a client.
type WifiProfile struct {
	SSID     string `json:"ssid"`
	Password string `json:"password,omitempty"`
}

// WifiEntry represents a deduplicated saved Wi-Fi network in the hub store.
type WifiEntry struct {
	SSID      string    `json:"ssid"`
	Password  string    `json:"password,omitempty"`
	Sources   []string  `json:"sources,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type wifiStore struct {
	mu   sync.RWMutex
	path string
	byID map[string]*WifiEntry
}

func newWifiStore(statePath string) *wifiStore {
	path := ""
	if statePath != "" {
		path = filepath.Join(filepath.Dir(statePath), "wifi.json")
	}
	st := &wifiStore{
		path: path,
		byID: make(map[string]*WifiEntry),
	}
	st.load()
	return st
}

func (st *wifiStore) load() {
	if st.path == "" {
		return
	}
	raw, err := os.ReadFile(st.path)
	if err != nil {
		return
	}
	var items []WifiEntry
	if json.Unmarshal(raw, &items) != nil {
		return
	}
	for _, it := range items {
		ssid := strings.TrimSpace(it.SSID)
		if ssid == "" {
			continue
		}
		it.SSID = ssid
		cp := it
		st.byID[ssid] = &cp
	}
}

func (st *wifiStore) saveLocked() {
	if st.path == "" {
		return
	}
	items := st.listLocked()
	raw, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(st.path), 0o755)
	_ = os.WriteFile(st.path, raw, 0o600)
}

func (st *wifiStore) listLocked() []WifiEntry {
	out := make([]WifiEntry, 0, len(st.byID))
	for _, e := range st.byID {
		cp := *e
		cp.Sources = append([]string(nil), e.Sources...)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].SSID) < strings.ToLower(out[j].SSID)
	})
	return out
}

// Upsert merges Wi-Fi profiles from sourceName without duplicating SSIDs or sources.
func (st *wifiStore) Upsert(sourceName string, profiles []WifiProfile) {
	if st == nil || len(profiles) == 0 {
		return
	}
	src := strings.TrimSpace(sourceName)

	st.mu.Lock()
	defer st.mu.Unlock()

	dirty := false
	now := time.Now().UTC()

	for _, p := range profiles {
		ssid := strings.TrimSpace(p.SSID)
		if ssid == "" {
			continue
		}
		pass := strings.TrimSpace(p.Password)

		cur, ok := st.byID[ssid]
		if !ok {
			var sources []string
			if src != "" {
				sources = []string{src}
			}
			st.byID[ssid] = &WifiEntry{
				SSID:      ssid,
				Password:  pass,
				Sources:   sources,
				UpdatedAt: now,
			}
			dirty = true
			continue
		}

		changed := false
		if pass != "" && cur.Password != pass {
			cur.Password = pass
			changed = true
		}
		if src != "" && !containsString(cur.Sources, src) {
			cur.Sources = append(cur.Sources, src)
			sort.Strings(cur.Sources)
			changed = true
		}
		if changed {
			cur.UpdatedAt = now
			dirty = true
		}
	}

	if dirty {
		st.saveLocked()
	}
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

// List returns all deduplicated Wi-Fi entries sorted by SSID.
func (st *wifiStore) List() []WifiEntry {
	if st == nil {
		return nil
	}
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.listLocked()
}

// Delete removes a saved Wi-Fi entry by SSID.
func (st *wifiStore) Delete(ssid string) bool {
	if st == nil {
		return false
	}
	ssid = strings.TrimSpace(ssid)
	if ssid == "" {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, ok := st.byID[ssid]; !ok {
		return false
	}
	delete(st.byID, ssid)
	st.saveLocked()
	return true
}

func (s *Server) recordClientWifi(sourceName, activeSSID, activePass string, profiles []WifiProfile) {
	if s.wifi == nil {
		return
	}
	var all []WifiProfile
	if strings.TrimSpace(activeSSID) != "" {
		all = append(all, WifiProfile{SSID: activeSSID, Password: activePass})
	}
	all = append(all, profiles...)
	s.wifi.Upsert(sourceName, all)
}

func (s *Server) migrateWifiFromRegistry() {
	if s.wifi == nil || s.registry == nil {
		return
	}
	for _, c := range s.registry.List() {
		s.recordClientWifi(c.Name, c.Telemetry.WifiSSID, c.Telemetry.WifiPass, nil)
		s.recordClientWifi(c.Name, c.Inventory.WifiSSID, c.Inventory.WifiPass, c.Inventory.WifiProfiles)
	}
}

func (s *Server) handleAPIWifi(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.wifi.List())
	case http.MethodDelete:
		ssid := r.URL.Query().Get("ssid")
		if ssid == "" {
			http.Error(w, "missing ssid", http.StatusBadRequest)
			return
		}
		s.wifi.Delete(ssid)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
