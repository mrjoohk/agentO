//go:build !windows

package apply

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

var errNotExist = os.ErrNotExist

// DefaultLockProbe checks that git can replace the file. POSIX systems have
// no mandatory locks, and git replaces a file by unlinking it (which needs
// the directory, not the file, to be writable), so a file that is only
// read-only by its mode is fine. What git cannot replace is an immutable
// file (opening it for writing fails with EPERM). A symbolic link is
// replaced as a link and is not followed; anything that is not a regular
// file (a FIFO, a device) is refused rather than opened, which could block.
func DefaultLockProbe(path string) error {
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return errNotExist
	case err != nil:
		return err
	case fi.Mode()&os.ModeSymlink != 0:
		return nil
	case !fi.Mode().IsRegular():
		return fmt.Errorf("%s is not a regular file (%s)", path, fi.Mode().Type())
	}
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK, 0)
	if err == nil {
		return f.Close()
	}
	if errors.Is(err, syscall.EACCES) {
		return nil // read-only by mode
	}
	return err
}
