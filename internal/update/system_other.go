//go:build !linux && !darwin

package update

import (
	"errors"
	"os"
)

func canWrite(string) bool          { return false }
func hasCapabilities(string) bool   { return false }
func keepOwner(string, os.FileInfo) {}
func start([]string) error          { return errors.ErrUnsupported }
