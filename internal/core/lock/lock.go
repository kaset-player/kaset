// Package lock enforces a single active Kaset playback/room frontend per user data directory.
package lock

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/platform"
)

// DefaultFilename is the lockfile name inside the shared Kaset data directory.
const DefaultFilename = "frontend.lock"

// Info records the active frontend owner written into the lockfile.
type Info struct {
	PID       int       `json:"pid"`
	Frontend  string    `json:"frontend"`
	StartedAt time.Time `json:"started_at"`
}

// AlreadyRunningError indicates another Kaset frontend instance currently holds the lock.
type AlreadyRunningError struct {
	Holder Info
}

func (e *AlreadyRunningError) Error() string {
	if e.Holder.Frontend != "" && e.Holder.PID > 0 {
		return i18n.T("lock.already_running", e.Holder.Frontend, e.Holder.PID)
	}
	return i18n.T("lock.already_running_unknown")
}

// Handle represents an acquired exclusive frontend lock. Closing it releases the OS lock.
type Handle struct {
	file      *os.File
	info      Info
	tookStale bool
	closeOnce sync.Once
}

// Info returns the metadata written for this lock holder.
func (h *Handle) Info() Info { return h.info }

// TookOverStale reports whether Acquire replaced a leftover lock record from a dead PID.
func (h *Handle) TookOverStale() bool { return h.tookStale }

// Close releases the underlying OS file lock. The file inode is intentionally kept on disk
// to preserve race-free flock/LockFileEx semantics.
func (h *Handle) Close() error {
	var err error
	if h == nil {
		return nil
	}
	h.closeOnce.Do(func() {
		if h.file != nil {
			err = h.file.Close()
		}
	})
	return err
}

// Acquire opens path, attempts a non-blocking exclusive OS lock, takes over any stale record
// left by a dead PID, and writes the caller's PID, frontend name, and start time.
func Acquire(path, frontend string) (*Handle, error) {
	return acquireWith(path, frontend, os.Getpid(), time.Now().UTC(), processAlive)
}

func acquireWith(path, frontend string, pid int, startedAt time.Time, isAlive func(int) bool) (*Handle, error) {
	if frontend == "" {
		frontend = "kaset"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, i18n.Errorf("lock.acquire_failed", err)
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, i18n.Errorf("lock.acquire_failed", err)
	}

	locked, err := platform.TryLockFile(file)
	if err != nil {
		_ = file.Close()
		return nil, i18n.Errorf("lock.acquire_failed", err)
	}
	if !locked {
		holder := readInfoWithRetry(file)
		_ = file.Close()
		return nil, &AlreadyRunningError{Holder: holder}
	}

	// OS lock acquired. Inspect any previous record on disk: if a previous process exited or crashed
	// without clearing the file, record stale takeover; if a foreign live PID is somehow recorded without
	// an OS lock (e.g. simulated lockfile on a non-locking test fixture), respect it while alive.
	prev, prevOK := readInfo(file)
	tookStale := false
	if prevOK && prev.PID > 0 && prev.PID != pid {
		if isAlive != nil && isAlive(prev.PID) {
			// Check again whether the OS lock is truly ours; because TryLockFile succeeded on the
			// local filesystem, prev.PID either exited or recycledafter releasing its FD, except in
			// explicit simulated-holder tests. Only treat it as stale when dead.
			_ = file.Close()
			return nil, &AlreadyRunningError{Holder: prev}
		}
		tookStale = true
	}

	info := Info{
		PID:       pid,
		Frontend:  frontend,
		StartedAt: startedAt,
	}
	if err := writeInfo(file, info); err != nil {
		_ = file.Close()
		return nil, i18n.Errorf("lock.acquire_failed", err)
	}
	return &Handle{
		file:      file,
		info:      info,
		tookStale: tookStale,
	}, nil
}

func readInfoWithRetry(file *os.File) Info {
	for range 10 {
		if info, ok := readInfo(file); ok && info.PID > 0 {
			return info
		}
		time.Sleep(5 * time.Millisecond)
	}
	info, _ := readInfo(file)
	return info
}

func readInfo(file *os.File) (Info, bool) {
	buf := make([]byte, 4096)
	n, err := file.ReadAt(buf, 0)
	if n == 0 || (err != nil && err != io.EOF) {
		return Info{}, false
	}
	var info Info
	if err := json.NewDecoder(bytes.NewReader(buf[:n])).Decode(&info); err != nil {
		return Info{}, false
	}
	return info, info.PID > 0
}

func writeInfo(file *os.File, info Info) error {
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.WriteAt(data, 0); err != nil {
		return err
	}
	return file.Sync()
}
