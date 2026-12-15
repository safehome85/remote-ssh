package updater

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type versionResp struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// BaseURLFromWS converts wss://host/ws -> https://host.
func BaseURLFromWS(wsURL string) string {
	u := strings.Replace(wsURL, "wss://", "https://", 1)
	u = strings.Replace(u, "ws://", "http://", 1)
	u = strings.TrimSuffix(u, "/ws")
	return strings.TrimRight(u, "/")
}

// CheckAndApply checks /agent/version and replaces the running binary if SHA-256 differs.
// Returns true if an update was applied and the process should exit/restart.
func CheckAndApply(baseURL string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	exePath, err := os.Executable()
	if err != nil {
		return false
	}
	curHash, err := fileSHA256(exePath)
	if err != nil {
		return false
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(baseURL + "/agent/version")
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return false
	}
	var vr versionResp
	err = json.NewDecoder(resp.Body).Decode(&vr)
	_ = resp.Body.Close()
	if err != nil || vr.SHA256 == "" || strings.EqualFold(vr.SHA256, curHash) {
		return false
	}

	log.Printf("new agent version %s available (sha256=%s), downloading...", vr.Version, vr.SHA256)
	dlResp, err := client.Get(baseURL + "/download/support-agent.exe")
	if err != nil || dlResp.StatusCode != http.StatusOK {
		if dlResp != nil {
			_ = dlResp.Body.Close()
		}
		return false
	}
	defer dlResp.Body.Close()

	newPath := exePath + ".new"
	out, err := os.OpenFile(newPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return false
	}
	_, copyErr := io.Copy(out, dlResp.Body)
	_ = out.Close()
	if copyErr != nil {
		_ = os.Remove(newPath)
		return false
	}

	gotHash, err := fileSHA256(newPath)
	if err != nil || !strings.EqualFold(gotHash, vr.SHA256) {
		log.Printf("update sha256 mismatch: got %s want %s", gotHash, vr.SHA256)
		_ = os.Remove(newPath)
		return false
	}

	oldPath := exePath + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		_ = os.Remove(newPath)
		return false
	}
	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Rename(oldPath, exePath)
		return false
	}

	log.Printf("updated agent binary to %s, restarting...", vr.Version)
	return true
}

// RestartSelf exits with code 1 under service recovery or spawns a fresh user-mode process.
func RestartSelf(isService bool) {
	if isService {
		os.Exit(1)
	}
	if exe, err := os.Executable(); err == nil {
		_ = exec.Command(exe, "--run").Start()
	}
	os.Exit(0)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
