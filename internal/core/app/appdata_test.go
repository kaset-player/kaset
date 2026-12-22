package app

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/kaset-player/kaset/internal/core/appdata"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/library"
)

func TestServiceCheckDataDirRefusesNewerAndInitializesCurrent(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}

	// Write a future schema_version in meta.json; CheckDataDir and Playlists must refuse without creating library.db.
	if err := appdata.Write(paths.DataDir(), appdata.Meta{
		SchemaVersion: library.SupportedSchemaVersion() + 1,
		WrittenBy:     appdata.WrittenBy{App: FrontendGUI, Version: "9.9.9"},
	}); err != nil {
		t.Fatal(err)
	}

	svc := NewForFrontend(nil, FrontendTUI)
	err = svc.CheckDataDir(context.Background())
	var newer *NewerDataError
	if !errors.As(err, &newer) {
		t.Fatalf("expected *NewerDataError, got %T (%v)", err, err)
	}
	if _, statErr := os.Stat(paths.Library); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("library.db must not be created when data dir is newer: statErr=%v", statErr)
	}

	// Remove future meta.json -> CheckDataDir initializes migrations and writes current meta.json.
	if err := os.Remove(appdata.MetaPath(paths.DataDir())); err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckDataDir(context.Background()); err != nil {
		t.Fatalf("CheckDataDir on fresh dir failed: %v", err)
	}
	meta, err := appdata.Read(paths.DataDir())
	if err != nil || meta.SchemaVersion != library.SupportedSchemaVersion() || meta.WrittenBy.App != FrontendTUI {
		t.Fatalf("unexpected written meta.json: %+v err=%v", meta, err)
	}
}
