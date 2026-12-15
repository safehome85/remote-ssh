package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// Snippet represents a reusable PowerShell script in the library.
type Snippet struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Command string `json:"command"`
}

type snippetStore struct {
	mu   sync.RWMutex
	path string
	list []Snippet
}

func newSnippetStore(path string) *snippetStore {
	st := &snippetStore{path: path}
	if path != "" {
		if raw, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(raw, &st.list)
		}
	}
	if len(st.list) == 0 {
		st.list = []Snippet{
			{ID: "anydesk", Name: "AnyDesk ID и статус", Command: `$id=''; $f='C:\ProgramData\AnyDesk\ad_svc.trace'; if(Test-Path $f){$m=Select-String $f -Pattern 'Client-ID:\s*(\d+)'|Select -Last 1; if($m){$id=$m.Matches[0].Groups[1].Value}}; "Status: $((Get-Service AnyDesk -ErrorAction SilentlyContinue).Status) | ID: $id"`},
			{ID: "1c-cache", Name: "Очистить кэш 1С", Command: `Get-ChildItem "$env:LOCALAPPDATA\1C\1cv8\*-*-*-*-*" -ErrorAction SilentlyContinue | Remove-Item -Recurse -Force -ErrorAction SilentlyContinue; "Кэш 1С очищен"`},
			{ID: "net-reset", Name: "Сбросить DNS и обновить IP", Command: `ipconfig /flushdns; ipconfig /registerdns`},
			{ID: "disks-smart", Name: "Проверить диски (S.M.A.R.T.)", Command: `Get-PhysicalDisk | Select-Object FriendlyName,MediaType,HealthStatus,OperationalStatus | Format-Table -AutoSize | Out-String`},
			{ID: "disks-free", Name: "Свободное место на дисках", Command: `Get-PSDrive -PSProvider FileSystem | Where-Object {$_.Used -ne $null} | Select-Object Name,@{N='FreeGB';E={[math]::Round($_.Free/1GB,1)}},@{N='UsedGB';E={[math]::Round($_.Used/1GB,1)}} | Format-Table -AutoSize | Out-String`},
		}
		st.saveLocked()
	}
	return st
}

func (st *snippetStore) saveLocked() {
	if st.path == "" {
		return
	}
	raw, err := json.MarshalIndent(st.list, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(st.path), 0o755)
	_ = os.WriteFile(st.path, raw, 0o600)
}

func (s *Server) handleAPISnippets(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		s.snippets.mu.RLock()
		defer s.snippets.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.snippets.list)
		return
	}
	if r.Method == http.MethodPost {
		var req Snippet
		if err := json.NewDecoder(io.LimitReader(r.Body, 16384)).Decode(&req); err != nil || req.Name == "" || req.Command == "" {
			http.Error(w, "name and command are required", http.StatusBadRequest)
			return
		}
		s.snippets.mu.Lock()
		if req.ID == "" {
			req.ID = fmt.Sprintf("sn-%d", len(s.snippets.list)+1)
		}
		updated := false
		for i := range s.snippets.list {
			if s.snippets.list[i].ID == req.ID {
				s.snippets.list[i] = req
				updated = true
				break
			}
		}
		if !updated {
			s.snippets.list = append(s.snippets.list, req)
		}
		s.snippets.saveLocked()
		s.snippets.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(req)
		return
	}
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}

func (s *Server) handleAPISnippetsDelete(w http.ResponseWriter, r *http.Request) {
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
	s.snippets.mu.Lock()
	kept := s.snippets.list[:0]
	for _, x := range s.snippets.list {
		if x.ID != req.ID {
			kept = append(kept, x)
		}
	}
	s.snippets.list = kept
	s.snippets.saveLocked()
	s.snippets.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}
