package hub

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

type fileEntry struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	IsDir   bool      `json:"is_dir"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mod_time"`
}

func (s *Server) dialSFTP(targetOrID string) (*sftp.Client, func(), error) {
	sshCli, _, err := s.dialClientSSH(targetOrID)
	if err != nil {
		return nil, nil, err
	}
	sc, err := sftp.NewClient(sshCli)
	if err != nil {
		_ = sshCli.Close()
		return nil, nil, err
	}
	cleanup := func() {
		_ = sc.Close()
		_ = sshCli.Close()
	}
	return sc, cleanup, nil
}

func normalizeSFTPPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, `/`)
	if p == "" {
		return "C:/"
	}
	if len(p) == 2 && p[1] == ':' {
		return p + "/"
	}
	return p
}

func (s *Server) handleFilesList(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if sess, _, ok := s.lookupAndroid(id); ok {
		if rawPath == "" || rawPath == "C:/" {
			rawPath = "/sdcard"
		}
		out, err := sess.call("files_list", map[string]any{"path": rawPath}, 15*time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(out))
		return
	}
	if _, _, info, ok := s.registry.LookupTarget(id); ok && info.Platform == "mikrotik" {
		if rawPath == "" || rawPath == "C:/" {
			rawPath = "/"
		}
	}
	dir := normalizeSFTPPath(rawPath)

	sc, cleanup, err := s.dialSFTP(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer cleanup()

	entries, err := sc.ReadDir(dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	out := make([]fileEntry, 0, len(entries))
	for _, e := range entries {
		full := path.Join(dir, e.Name())
		out = append(out, fileEntry{
			Name:    e.Name(),
			Path:    full,
			IsDir:   e.IsDir(),
			Size:    e.Size(),
			ModTime: e.ModTime(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"path":  dir,
		"items": out,
	})
}

func (s *Server) handleFilesDownload(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if sess, _, ok := s.lookupAndroid(id); ok {
		out, err := sess.call("files_read", map[string]any{"path": rawPath}, 30*time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		raw, err := base64.StdEncoding.DecodeString(out)
		if err != nil {
			http.Error(w, "bad file encoding", http.StatusBadGateway)
			return
		}
		base := path.Base(rawPath)
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, base))
		_, _ = w.Write(raw)
		return
	}
	filePath := normalizeSFTPPath(rawPath)

	sc, cleanup, err := s.dialSFTP(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer cleanup()

	f, err := sc.Open(filePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer f.Close()

	base := path.Base(filePath)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, base))
	_, _ = io.Copy(w, f)
}

func (s *Server) handleFilesUpload(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := r.FormValue("id")
	rawDir := strings.TrimSpace(r.FormValue("path"))
	file, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	if sess, _, ok := s.lookupAndroid(id); ok {
		if rawDir == "" || rawDir == "C:/" {
			rawDir = "/sdcard"
		}
		dstPath := path.Join(rawDir, path.Base(hdr.Filename))
		buf := make([]byte, 256*1024)
		first := true
		for {
			n, rerr := file.Read(buf)
			if n > 0 {
				if _, err := sess.call("files_write", map[string]any{
					"path":   dstPath,
					"b64":    base64.StdEncoding.EncodeToString(buf[:n]),
					"append": !first,
				}, 20*time.Second); err != nil {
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
		s.registry.AddAudit("FILE_UPLOAD", id, clientIP(r), dstPath)
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if _, _, info, ok := s.registry.LookupTarget(id); ok && info.Platform == "mikrotik" {
		if rawDir == "" || rawDir == "C:/" {
			rawDir = "/"
		}
	}
	dir := normalizeSFTPPath(rawDir)

	sc, cleanup, err := s.dialSFTP(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer cleanup()

	dstPath := path.Join(dir, path.Base(hdr.Filename))
	dst, err := sc.Create(dstPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.registry.AddAudit("FILE_UPLOAD", id, clientIP(r), dstPath)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleFilesDelete(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) || r.Method != http.MethodPost {
		return
	}
	var req struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if sess, _, ok := s.lookupAndroid(req.ID); ok {
		if _, err := sess.call("files_delete", map[string]any{"path": req.Path}, 15*time.Second); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		s.registry.AddAudit("FILE_DELETE", req.ID, clientIP(r), req.Path)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	sc, cleanup, err := s.dialSFTP(req.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer cleanup()

	if err := sc.Remove(normalizeSFTPPath(req.Path)); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.registry.AddAudit("FILE_DELETE", req.ID, clientIP(r), req.Path)
	w.WriteHeader(http.StatusNoContent)
}
