//go:build windows

package apply

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var errNotExist = os.ErrNotExist

// DefaultLockProbe opens the file for reading with no sharing (dwShareMode
// 0). If an editor, IDE or build holds it open, Windows answers with a
// sharing violation and the apply stops before touching anything (AT61).
// Reading access only, so a read-only file is not reported as locked; the
// \\?\ prefix lifts the MAX_PATH limit for deep work trees.
func DefaultLockProbe(path string) error {
	if fi, err := os.Lstat(path); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return nil // git replaces the link itself
	}
	p, err := syscall.UTF16PtrFromString(longPath(path))
	if err != nil {
		return err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, 0, nil,
		syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) || errors.Is(err, syscall.ERROR_PATH_NOT_FOUND) {
			return errNotExist
		}
		return err
	}
	return syscall.CloseHandle(h)
}

func longPath(p string) string {
	if !filepath.IsAbs(p) || strings.HasPrefix(p, `\\?\`) {
		return p
	}
	p = filepath.Clean(p)
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}
