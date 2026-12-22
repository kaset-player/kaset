//go:build integration

package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
)

func TestRoomPlaysDirectExternalMP4(t *testing.T) {
	for _, name := range []string{"ffmpeg", "mpv", "yt-dlp"} {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("%s unavailable: %v", name, err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(paths.Config), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.Config, []byte("[player]\nmpv_extra_args = [\"--vo=null\", \"--ao=null\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	clip := filepath.Join(t.TempDir(), "video.mp4")
	ffmpeg := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i",
		"color=c=blue:s=64x64:r=25:d=3", "-c:v", "mpeg4", clip)
	if out, err := ffmpeg.CombinedOutput(); err != nil {
		t.Fatalf("MP4 fixture: %v: %s", err, out)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/video.mp4" || r.URL.RawQuery != "e=123&s=sample" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeFile(w, r, clip)
	}))
	defer server.Close()

	var playback roomPlayback
	defer playback.close()
	state := RoomState{
		Video: "web-fixture", Source: server.URL + "/video.mp4?e=123&s=sample",
		Paused: true, Position: 1, Revision: 1,
	}
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := playback.sync(ctx, nil, nil, nil, state, 0, true, func(string) {}); err != nil {
			t.Fatal(err)
		}
		if playback.ready {
			position, err := playback.playback.Position(ctx)
			if err == nil && position >= .8 && position <= 1.2 {
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("direct room video did not load and seek")
		case <-ticker.C:
		}
	}
}
