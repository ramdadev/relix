//go:build linux || darwin

package whatsapp

import "syscall"

// freeSpace returns how many bytes Relix can still write to the disk of a folder.
func freeSpace(folder string) (uint64, bool) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(folder, &fs); err != nil {
		return 0, false
	}
	return uint64(fs.Bavail) * uint64(fs.Bsize), true
}
