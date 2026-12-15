package hub

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type cliTokenRecord struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Hash       string    `json:"hash,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at,omitempty"`
}

type cliTokenStore struct {
	mu   sync.Mutex
	path string
	list []cliTokenRecord
}

func newCLITokenStore(path string) *cliTokenStore {
	s := &cliTokenStore{path: path}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(raw, &s.list)
		}
	}
	return s
}

func hashCLIToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *cliTokenStore) saveLocked() {
	if s.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(s.path), 0755)
	b, err := json.MarshalIndent(s.list, "", "  ")
	if err == nil {
		_ = os.WriteFile(s.path, b, 0600)
	}
}

func (s *Server) cliTokensPath() string {
	if s.cfg.StatePath != "" {
		return filepath.Join(filepath.Dir(s.cfg.StatePath), "cli_tokens.json")
	}
	return ""
}

func (s *cliTokenStore) Create(name string) (cliTokenRecord, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "CLI Device"
	}
	var idBytes [6]byte
	var tokBytes [24]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		return cliTokenRecord{}, "", err
	}
	if _, err := rand.Read(tokBytes[:]); err != nil {
		return cliTokenRecord{}, "", err
	}
	raw := "sct_" + hex.EncodeToString(tokBytes[:])
	rec := cliTokenRecord{
		ID:        hex.EncodeToString(idBytes[:]),
		Name:      name,
		Hash:      hashCLIToken(raw),
		CreatedAt: time.Now().UTC(),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, rec)
	s.saveLocked()
	rec.Hash = ""
	return rec, raw, nil
}

func (s *cliTokenStore) List() []cliTokenRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]cliTokenRecord, len(s.list))
	for i, r := range s.list {
		r.Hash = ""
		out[i] = r
	}
	return out
}

func (s *cliTokenStore) Revoke(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.list {
		if r.ID == id {
			s.list = append(s.list[:i], s.list[i+1:]...)
			s.saveLocked()
			return true
		}
	}
	return false
}

func (s *cliTokenStore) Verify(raw string) (cliTokenRecord, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "sct_") {
		return cliTokenRecord{}, false
	}
	h := hashCLIToken(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.list {
		if s.list[i].Hash == h {
			s.list[i].LastUsedAt = time.Now().UTC()
			rec := s.list[i]
			rec.Hash = ""
			return rec, true
		}
	}
	return cliTokenRecord{}, false
}

func (s *Server) handleAPICLITokens(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		http.Error(w, "CLI tokens cannot manage tokens; use web admin", http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.tokens.List())
	case http.MethodPost:
		var req struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		rec, raw, err := s.tokens.Create(req.Name)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.registry.AddAudit("CLI_TOKEN_CREATE", rec.Name, clientIP(r), rec.ID)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"record": rec,
			"token":  raw,
		})
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" || !s.tokens.Revoke(id) {
			http.Error(w, "token not found", http.StatusNotFound)
			return
		}
		s.registry.AddAudit("CLI_TOKEN_REVOKE", id, clientIP(r), "")
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleDownloadCLI(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/download/support-ctl/")
	allowed := map[string]string{
		"darwin-arm64":      "support-ctl-darwin-arm64",
		"darwin-amd64":      "support-ctl-darwin-amd64",
		"windows-amd64.exe": "support-ctl-windows-amd64.exe",
	}
	fileName, ok := allowed[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	binDir := "/var/lib/support-hub/cli-bin"
	if s.cfg.StatePath != "" {
		binDir = filepath.Join(filepath.Dir(s.cfg.StatePath), "cli-bin")
	}
	p := filepath.Join(binDir, fileName)
	if _, err := os.Stat(p); err != nil {
		http.Error(w, "CLI binary not found on server", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Disposition", "attachment; filename="+fileName)
	http.ServeFile(w, r, p)
}
