//go:build !windows

package sshd

import (
	"os/exec"

	"golang.org/x/crypto/ssh"
)

func runShell(ch ssh.Channel, cols, rows int, hasPTY bool, setResize func(func(int, int))) int {
	return runCmdWithChannel(exec.Command("/bin/sh"), ch)
}

func runExec(ch ssh.Channel, command string) int {
	return runCmdWithChannel(exec.Command("/bin/sh", "-c", command), ch)
}
