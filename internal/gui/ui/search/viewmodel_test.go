package search

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/youtube"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

type fakeYTRunner struct{ out []byte }

func (f fakeYTRunner) Run(_ context.Context, _ ...string) ([]byte, error) { return f.out, nil }

func TestSearchViewModelAndPlaybackController(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "run"))
	_ = os.MkdirAll(filepath.Join(tmp, "run"), 0o700)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")

	// Pre-populate one downloaded track in SQLite so Search marks it [Downloaded].
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	audioFile := filepath.Join(tmp, "downloaded.opus")
	if err := os.WriteFile(audioFile, []byte("opus"), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := library.Open(context.Background(), paths.Library)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.FinishDownload(context.Background(), library.Track{
		ID: "dQw4w9WgXcQ", Title: "Song One", Artist: "Artist A", Duration: 210, Path: audioFile,
	}); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	searchJSON := []byte(`{"entries":[` +
		`{"id":"dQw4w9WgXcQ","title":"Song One","uploader":"Artist A","duration":210},` +
		`{"id":"3JZ_D3ELwOQ","title":"Song Two","uploader":"Artist B","duration":180}` +
		`]}`)
	svc := app.NewForFrontend(youtube.New(fakeYTRunner{out: searchJSON}), app.FrontendGUI)

	var activeFake *player.FakePlayer
	svc.SetPlayerStarter(func(_ context.Context, opts player.Options) (player.Player, error) {
		activeFake = player.NewFake(opts)
		return activeFake, nil
	})

	br := bridge.New(context.Background(), svc, func(fn func()) { fn() })
	defer br.Close()
	ctrl := bridge.NewController(br)
	defer ctrl.StopAll()
	vm := NewViewModel(br, ctrl)

	vm.Submit("test query")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := vm.State()
		if !st.Loading && len(st.Rows) == 2 {
			if !st.Rows[0].Downloaded || st.Rows[1].Downloaded {
				t.Fatalf("expected row 0 downloaded=true and row 1 downloaded=false, got %+v", st.Rows)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(vm.State().Rows) != 2 {
		t.Fatalf("search did not complete: %+v", vm.State())
	}

	// Play row 0 -> starts playback, next/previous/pause/seek/volume all drive Player.
	vm.PlayRow(0)
	for time.Now().Before(deadline) {
		if ctrl.Snapshot().Playing {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	snap := ctrl.Snapshot()
	if !snap.Playing || snap.Current.ID != "dQw4w9WgXcQ" {
		t.Fatalf("expected dQw4w9WgXcQ playing, got %+v", snap)
	}

	ctrl.TogglePlayPause()
	if !ctrl.Snapshot().Paused {
		t.Fatal("expected Paused=true after TogglePlayPause")
	}
	ctrl.SeekTo(42)
	if ctrl.Snapshot().Position != 42 {
		t.Fatalf("expected Position=42, got %v", ctrl.Snapshot().Position)
	}
	ctrl.SetVolume(55)
	if ctrl.Snapshot().Volume != 55 {
		t.Fatalf("expected Volume=55, got %d", ctrl.Snapshot().Volume)
	}

	ctrl.Next()
	for time.Now().Before(deadline) {
		if ctrl.Snapshot().Current.ID == "3JZ_D3ELwOQ" && ctrl.Snapshot().Playing {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("expected Next() to advance to 3JZ_D3ELwOQ, got %+v", ctrl.Snapshot())
}
