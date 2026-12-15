//go:build !windows

package installer

import (
	"context"
	"os"
)

// RunOrInstall is a no-op on non-Windows platforms.
func RunOrInstall(run func(ctx context.Context)) (bool, string) {
	return false, os.TempDir()
}
