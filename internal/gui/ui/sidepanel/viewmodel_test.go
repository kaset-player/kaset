package sidepanel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

func TestSidePanelQueueAndLyricsSidecar(t *testing.T) {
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

	// Write a downloaded audio file + .lrc sidecar so Lyrics tab loads it automatically.
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	audioPath := filepath.Join(tmp, "song1.opus")
	lrcPath := filepath.Join(tmp, "song1.lrc")
	if err := os.WriteFile(audioPath, []byte("opus"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lrcPath, []byte("[00:01.00] Hello from Kaset lyrics"), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := library.Open(context.Background(), paths.Library)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.FinishDownload(context.Background(), library.Track{
		ID: "dQw4w9WgXcQ", Title: "Song One", Path: audioPath,
	}); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	svc := app.NewForFrontend(youtube.New(nil), app.FrontendGUI)
	svc.SetPlayerStarter(func(_ context.Context, opts player.Options) (player.Player, error) {
		return player.NewFake(opts), nil
	})
	br := bridge.New(context.Background(), svc, func(fn func()) { fn() })
	defer br.Close()
	ctrl := bridge.NewController(br)
	defer ctrl.StopAll()

	vm := NewViewModel(br, ctrl)
	ctrl.PlayList([]youtube.Result{
		{ID: "dQw4w9WgXcQ", Title: "Song One"},
		{ID: "3JZ_D3ELwOQ", Title: "Song Two"},
	}, 0)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := vm.State()
		if len(st.Items) == 2 && strings.Contains(st.Lyrics, "Hello from Kaset lyrics") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	st := vm.State()
	if len(st.Items) != 2 || !strings.Contains(st.Lyrics, "Hello from Kaset lyrics") {
		t.Fatalf("unexpected side panel state: %+v", st)
	}
	vm.RemoveItem(1)
	if len(vm.State().Items) != 1 {
		t.Fatalf("expected 1 remaining queue item after RemoveItem(1), got %d", len(vm.State().Items))
	}
}
