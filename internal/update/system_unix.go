//go:build linux || darwin

package update

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func canWrite(folder string) bool { return unix.Access(folder, unix.W_OK|unix.X_OK) == nil }

func hasCapabilities(path string) bool {
	size, err := unix.Getxattr(path, "security.capability", nil)
	return err == nil && size > 0
}

// keepOwner matters when Relix runs as root but its file belongs to someone else.
func keepOwner(path string, like os.FileInfo) {
	if owner, ok := like.Sys().(*syscall.Stat_t); ok {
		os.Chown(path, int(owner.Uid), int(owner.Gid)) // only root can, and only then it differs
	}
}

func start(env []string) error { return syscall.Exec(program, os.Args, env) }
