// Package appdata manages shared data-directory metadata and schema version compatibility
// across kaset frontends (kaset TUI/CLI and kaset-gui).
package appdata

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// MetaFilename is the metadata file stored inside the shared Kaset data directory.
const MetaFilename = "meta.json"

// WrittenBy records which frontend binary and release version last updated the data schema.
type WrittenBy struct {
	App     string `json:"app"`
	Version string `json:"version"`
}

// Meta describes the on-disk schema metadata stored in meta.json.
type Meta struct {
	SchemaVersion int       `json:"schema_version"`
	WrittenBy     WrittenBy `json:"written_by"`
	UpdatedAt     time.Time `json:"updated_at,omitempty"`
}

// NewerSchemaError is returned when the shared data directory was written by a binary
// with a higher schema_version than the running binary supports.
type NewerSchemaError struct {
	DataVersion      int
	SupportedVersion int
	WrittenBy        WrittenBy
}

func (e *NewerSchemaError) Error() string {
	if e.WrittenBy.App != "" && e.WrittenBy.Version != "" {
		return i18n.T("appdata.newer_schema_writer", e.DataVersion, e.WrittenBy.App, e.WrittenBy.Version, e.SupportedVersion)
	}
	return i18n.T("appdata.newer_schema", e.DataVersion, e.SupportedVersion)
}

// Outcome reports what Ensure did after inspecting meta.json.
type Outcome int

const (
	// OutcomeEqual indicates the on-disk schema version already matches supportedVersion.
	OutcomeEqual Outcome = iota
	// OutcomeMigrated indicates the data directory was initialized or migrated from an older version.
	OutcomeMigrated
)

// MetaPath returns the full path to meta.json inside dataDir.
func MetaPath(dataDir string) string {
	return filepath.Join(dataDir, MetaFilename)
}

// Read loads Meta from dataDir/meta.json. It returns os.ErrNotExist when absent.
func Read(dataDir string) (Meta, error) {
	f, err := os.Open(MetaPath(dataDir))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Meta{}, os.ErrNotExist
		}
		return Meta{}, i18n.Errorf("appdata.read_failed", err)
	}
	defer func() { _ = f.Close() }()
	var m Meta
	if err := json.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&m); err != nil {
		return Meta{}, i18n.Errorf("appdata.read_failed", err)
	}
	if m.SchemaVersion < 1 {
		return Meta{}, i18n.Errorf("appdata.read_failed", errors.New("invalid schema_version"))
	}
	return m, nil
}

// Write atomically writes Meta to dataDir/meta.json.
func Write(dataDir string, m Meta) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return i18n.Errorf("appdata.write_failed", err)
	}
	tmp, err := os.CreateTemp(dataDir, ".meta-*")
	if err != nil {
		return i18n.Errorf("appdata.write_failed", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	err = enc.Encode(m)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return i18n.Errorf("appdata.write_failed", err)
	}
	if err := os.Rename(tmp.Name(), MetaPath(dataDir)); err != nil {
		return i18n.Errorf("appdata.write_failed", err)
	}
	return nil
}

// Ensure validates dataDir's schema version against supportedVersion:
//   - newer than supportedVersion: returns *NewerSchemaError without modifying any files.
//   - older or absent: invokes migrate (if non-nil) and atomically writes updated meta.json.
//   - equal: continues without modifying meta.json.
func Ensure(
	ctx context.Context,
	dataDir string,
	supportedVersion int,
	writer WrittenBy,
	migrate func(context.Context) error,
) (Outcome, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	existing, err := Read(dataDir)
	switch {
	case err == nil:
		if existing.SchemaVersion > supportedVersion {
			return 0, &NewerSchemaError{
				DataVersion:      existing.SchemaVersion,
				SupportedVersion: supportedVersion,
				WrittenBy:        existing.WrittenBy,
			}
		}
		if existing.SchemaVersion == supportedVersion {
			return OutcomeEqual, nil
		}
	case errors.Is(err, os.ErrNotExist):
	default:
		return 0, err
	}

	if migrate != nil {
		if err := migrate(ctx); err != nil {
			return 0, err
		}
	}
	updated := Meta{
		SchemaVersion: supportedVersion,
		WrittenBy:     writer,
		UpdatedAt:     time.Now().UTC(),
	}
	if err := Write(dataDir, updated); err != nil {
		return 0, err
	}
	return OutcomeMigrated, nil
}
