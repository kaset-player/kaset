package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/library"
)

type fakeLocalRunner struct {
	jsonOut []byte
}

func (f fakeLocalRunner) Run(_ context.Context, _ string, _ ...string) ([]byte, error) {
	return f.jsonOut, nil
}

func TestServiceLocalFolderScanAndSearch(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))

	musicDir := filepath.Join(tmp, "music")
	if err := os.MkdirAll(musicDir, 0o700); err != nil {
		t.Fatal(err)
	}
	songPath := filepath.Join(musicDir, "track.flac")
	if err := os.WriteFile(songPath, []byte("fake-flac"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := New(nil)
	svc.localRunner = fakeLocalRunner{jsonOut: []byte(`{
		"streams": [{"codec_type": "audio"}],
		"format": {"duration": "180.0", "tags": {"title": "Deneme Şarkı", "artist": "Sanatçı", "album": "Albüm"}}
	}`)}

	ctx := context.Background()
	addedPath, err := svc.AddLocalFolder(ctx, musicDir)
	if err != nil {
		t.Fatalf("AddLocalFolder: %v", err)
	}
	folders, err := svc.LocalFolders(ctx)
	if err != nil || len(folders) != 1 || folders[0] != addedPath {
		t.Fatalf("LocalFolders: %v %v", folders, err)
	}

	summary, err := svc.ScanLocalFolders(ctx)
	if err != nil {
		t.Fatalf("ScanLocalFolders: %v", err)
	}
	if summary.Folders != 1 || summary.Added != 1 || summary.Missing != 0 {
		t.Fatalf("unexpected scan summary: %+v", summary)
	}

	// Appears in LibraryResults without a YouTube URL.
	libResults, err := svc.LibraryResults(ctx)
	if err != nil || len(libResults) != 1 {
		t.Fatalf("LibraryResults: %v %v", libResults, err)
	}
	if libResults[0].Title != "Deneme Şarkı" || libResults[0].URL != "" {
		t.Fatalf("unexpected library result: %+v", libResults[0])
	}

	// SearchLocal finds it offline.
	found, err := svc.SearchLocal(ctx, "Albüm")
	if err != nil || len(found) != 1 {
		t.Fatalf("SearchLocal: %v %v", found, err)
	}

	// Removing file on disk and rescanning marks it missing without deleting the DB row.
	if err := os.Remove(songPath); err != nil {
		t.Fatal(err)
	}
	summary2, err := svc.ScanLocalFolders(ctx)
	if err != nil || summary2.Missing != 1 {
		t.Fatalf("expected 1 missing after remove: %+v err=%v", summary2, err)
	}
	libResults2, err := svc.LibraryResults(ctx)
	if err != nil || len(libResults2) != 0 {
		t.Fatalf("missing track must not appear in LibraryResults: %v %v", libResults2, err)
	}
}

func TestLocalPlaybackOptionsSafe(t *testing.T) {
	opts := playerOptionsFromSettings(config.Settings{}, PlaybackMode{Video: true, Position: 10.5, Paused: true}, 70, false, false, true, t.TempDir())
	if !opts.LocalOnly || opts.Video || !opts.Paused || opts.Position != 10.5 || opts.External {
		t.Fatalf("unexpected local playback options: %+v", opts)
	}
}

func TestResultsFromTracksURLHandling(t *testing.T) {
	res := resultsFromTracks([]library.Track{
		{ID: "dQw4w9WgXcQ", Title: "YT", Source: "youtube"},
		{ID: "local-0123456789abcdef", Title: "Local", Source: "local"},
	})
	if res[0].URL == "" {
		t.Fatal("expected YouTube track to have WatchURL")
	}
	if res[1].URL != "" {
		t.Fatalf("expected local track to have empty URL, got %q", res[1].URL)
	}
}
