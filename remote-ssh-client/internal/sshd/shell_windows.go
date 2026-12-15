//go:build windows

package sshd

import (
	"context"
	"io"
	"os/exec"
	"syscall"

	"github.com/UserExistsError/conpty"
	"golang.org/x/crypto/ssh"
)

func runShell(ch ssh.Channel, cols, rows int, hasPTY bool, setResize func(func(int, int))) int {
	if hasPTY && conpty.IsConPtyAvailable() {
		cpty, err := conpty.Start("powershell.exe -NoLogo", conpty.ConPtyDimensions(cols, rows))
		if err == nil {
			defer cpty.Close()
			setResize(func(w, h int) {
				_ = cpty.Resize(w, h)
			})
			go func() {
				_, _ = io.Copy(cpty, ch)
				_ = cpty.Close()
			}()
			_, _ = io.Copy(ch, cpty)
			code, err := cpty.Wait(context.Background())
			if err != nil {
				return 1
			}
			return int(code)
		}
	}

	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return runCmdWithChannel(cmd, ch)
}

func runExec(ch ssh.Channel, command string) int {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return runCmdWithChannel(cmd, ch)
}
