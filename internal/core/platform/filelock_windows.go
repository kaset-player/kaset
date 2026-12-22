package platform

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// TryLockFile attempts an exclusive lock released when the file closes.
// It locks a high offset (1 GiB) so readers can still inspect metadata at offset 0.
func TryLockFile(file *os.File) (bool, error) {
	rangeStart := windows.Overlapped{Offset: 1 << 30}
	err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &rangeStart)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}
