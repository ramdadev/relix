//go:build !linux && !darwin

package whatsapp

func freeSpace(string) (uint64, bool) { return 0, false }
