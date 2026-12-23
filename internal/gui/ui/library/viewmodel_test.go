package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/youtube"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

type fakeMetaRunner struct{}

func (fakeMetaRunner) Run(_ context.Context, _ ...string) ([]byte, error) {
	return []byte(`{"id":"dQw4w9WgXcQ","title":"GUI Created Song","uploader":"Kaset","duration":195}`), nil
}

func TestGUIPlaylistAndExportSharedWithCoreAndTUI(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")

	guiSvc := app.NewForFrontend(youtube.New(fakeMetaRunner{}), app.FrontendGUI)
	br := bridge.New(context.Background(), guiSvc, func(fn func()) { fn() })
	defer br.Close()
	ctrl := bridge.NewController(br)
	defer ctrl.StopAll()

	vm := NewViewModel(br, ctrl)
	vm.CreatePlaylist("Shared Mix")

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if vm.State().SelectedPlaylist == "Shared Mix" && len(vm.State().Playlists) == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if vm.State().SelectedPlaylist != "Shared Mix" {
		t.Fatalf("playlist was not created: %+v", vm.State())
	}

	vm.AddTrackToSelectedPlaylist("dQw4w9WgXcQ")
	for time.Now().Before(deadline) {
		if len(vm.State().PlaylistTracks) == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(vm.State().PlaylistTracks) != 1 {
		t.Fatalf("track was not added to Shared Mix: %+v", vm.State())
	}

	// Verify TUI service reading the exact same shared data directory sees the playlist and track.
	tuiSvc := app.New(youtube.New(fakeMetaRunner{}))
	tuiLists, err := tuiSvc.Playlists(context.Background())
	if err != nil || len(tuiLists) != 1 || tuiLists[0].Name != "Shared Mix" || tuiLists[0].Count != 1 {
		t.Fatalf("TUI did not observe GUI-created playlist: %+v err=%v", tuiLists, err)
	}
	tuiTracks, err := tuiSvc.PlaylistResults(context.Background(), "Shared Mix")
	if err != nil || len(tuiTracks) != 1 || tuiTracks[0].Title != "GUI Created Song" {
		t.Fatalf("TUI did not observe GUI-added track: %+v err=%v", tuiTracks, err)
	}

	// Verify M3U export and playlist deletion.
	m3uPath := filepath.Join(tmp, "shared.m3u")
	vm.ExportSelectedPlaylistM3U(m3uPath)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(m3uPath); err == nil && strings.Contains(string(data), "#EXTM3U") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := os.Stat(m3uPath); err != nil {
		t.Fatalf("expected exported M3U file: %v", err)
	}

	vm.DeleteSelectedPlaylist()
	for time.Now().Before(deadline) {
		if len(vm.State().Playlists) == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("expected playlist deletion, still have: %+v", vm.State().Playlists)
}
