package platform

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// TryLockFile attempts an exclusive lock released when the file closes.
func TryLockFile(file *os.File) (bool, error) {
	err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
