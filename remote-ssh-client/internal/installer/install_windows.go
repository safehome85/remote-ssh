//go:build windows

package installer

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

const serviceName = "SupportAgent"

type serviceHandler struct {
	run func(ctx context.Context)
}

func (h *serviceHandler) Execute(args []string, r <-chan svc.ChangeRequest, s chan<- svc.Status) (bool, uint32) {
	s <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		h.run(ctx)
	}()

	s <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for c := range r {
		switch c.Cmd {
		case svc.Interrogate:
			s <- c.CurrentStatus
		case svc.Stop, svc.Shutdown:
			s <- svc.Status{State: svc.StopPending}
			cancel()
			<-done
			return false, 0
		}
	}
	return false, 0
}

// RunOrInstall handles Windows service execution, silent installation, or direct agent run.
// Returns true if installation/service handling took over and main should exit.
func RunOrInstall(run func(ctx context.Context)) (handled bool, dataDir string) {
	isSvc, err := svc.IsWindowsService()
	if err == nil && isSvc {
		_ = svc.Run(serviceName, &serviceHandler{run: run})
		return true, adminInstallDir()
	}

	exePath, err := os.Executable()
	if err != nil {
		return false, os.TempDir()
	}
	exeLower := strings.ToLower(exePath)

	for _, arg := range os.Args[1:] {
		if arg == "--run" {
			return false, filepath.Dir(exePath)
		}
	}

	if strings.HasPrefix(exeLower, strings.ToLower(adminInstallDir())) ||
		strings.HasPrefix(exeLower, strings.ToLower(userInstallDir())) {
		return false, filepath.Dir(exePath)
	}

	if isElevated() {
		if err := installService(exePath); err == nil {
			return true, adminInstallDir()
		}
	}

	// Fallback to user-mode autostart when running without admin privileges.
	_ = installUserAutostart(exePath)
	return true, userInstallDir()
}

func isElevated() bool {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY, &token); err != nil {
		return false
	}
	defer token.Close()
	return token.IsElevated()
}

func adminInstallDir() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "SupportAgent")
}

func userInstallDir() string {
	la := os.Getenv("LocalAppData")
	if la == "" {
		la = os.TempDir()
	}
	return filepath.Join(la, "SupportAgent")
}

func installService(srcExe string) error {
	dir := adminInstallDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dstExe := filepath.Join(dir, "support-agent.exe")

	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	if existing, err := m.OpenService(serviceName); err == nil {
		_, _ = existing.Control(svc.Stop)
		time.Sleep(1 * time.Second)
		_ = existing.Delete()
		_ = existing.Close()
		time.Sleep(500 * time.Millisecond)
	}

	if err := copyFile(srcExe, dstExe); err != nil {
		return err
	}

	s, err := m.CreateService(serviceName, dstExe, mgr.Config{
		DisplayName: "System Support Agent",
		Description: "Remote SSH support tunnel agent",
		StartType:   mgr.StartAutomatic,
	}, "--service")
	if err != nil {
		return err
	}
	defer s.Close()

	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 15 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
	}, 86400)

	return s.Start()
}

func installUserAutostart(srcExe string) error {
	dir := userInstallDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dstExe := filepath.Join(dir, "support-agent.exe")
	if err := copyFile(srcExe, dstExe); err != nil {
		return err
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err == nil {
		_ = k.SetStringValue(serviceName, `"`+dstExe+`" --run`)
		_ = k.Close()
	}

	cmd := exec.Command(dstExe, "--run")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NO_WINDOW,
	}
	return cmd.Start()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
