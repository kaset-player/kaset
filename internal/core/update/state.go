package update

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	protocol "github.com/kaset-player/kaset-protocol"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// DefaultCheckInterval is the minimum interval between automatic background checks.
const DefaultCheckInterval = 12 * time.Hour

// CheckState persists the shared last-checked timestamp, ETag, notification timestamp, and skipped version.
type CheckState struct {
	CheckedAt      time.Time `json:"checked_at,omitempty"`
	NotifiedAt     time.Time `json:"notified_at,omitempty"`
	ETag           string    `json:"etag,omitempty"`
	SkippedVersion string    `json:"skipped_version,omitempty"`
	Manifest       *Manifest `json:"manifest,omitempty"`
}

// LoadState reads update state from path, returning a zero state if absent.
func LoadState(path string) (CheckState, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return CheckState{}, nil
	}
	if err != nil {
		return CheckState{}, i18n.Errorf("update.state_read", err)
	}
	defer func() { _ = f.Close() }()
	var st CheckState
	if err := json.NewDecoder(io.LimitReader(f, 256<<10)).Decode(&st); err != nil {
		return CheckState{}, i18n.Errorf("update.state_parse", err)
	}
	return st, nil
}

// SaveState writes update state atomically to path.
func SaveState(path string, st CheckState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return i18n.Errorf("update.state_dir", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".update-state-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	err = enc.Encode(st)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return i18n.Errorf("update.state_write", err)
	}
	return os.Rename(tmp.Name(), path)
}

// ShouldCheck reports whether enough time has elapsed since the previous check.
func ShouldCheck(st CheckState, now time.Time, interval time.Duration) bool {
	if st.CheckedAt.IsZero() {
		return true
	}
	return now.Sub(st.CheckedAt) >= interval
}

// ShouldNotify reports whether a newer, unexpired, non-skipped manifest is available.
func ShouldNotify(st CheckState, currentVersion string, now time.Time) (Manifest, bool) {
	if st.Manifest == nil || !now.Before(st.Manifest.ExpiresAt) {
		return Manifest{}, false
	}
	cmp, err := protocol.CompareVersion(st.Manifest.Version, currentVersion)
	if err != nil || cmp <= 0 {
		return Manifest{}, false
	}
	if st.Manifest.Severity != "critical" && st.SkippedVersion == st.Manifest.Version {
		return Manifest{}, false
	}
	return *st.Manifest, true
}
