package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/kaset-player/kaset/internal/core/youtube"
)

func TestAccountPlaylistCache(t *testing.T) {
	configDir := t.TempDir()
	cacheDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	t.Setenv("XDG_CACHE_HOME", cacheDir)
	path := filepath.Join(configDir, "kaset", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[youtube]\ncookies_from_browser = \"firefox\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	service := New(youtube.New(downloadTestRunner(func(context.Context, ...string) ([]byte, error) {
		calls++
		if calls > 1 {
			return nil, errors.New("expired")
		}
		return []byte(`{"entries":[]}`), nil
	})))
	for i, step := range []struct {
		refresh, wantError bool
		count              int
	}{
		{false, false, 0},
		{true, false, 2},
		{false, false, 2},
		{true, true, 0},
		{false, false, 0},
	} {
		result, err := service.AccountPlaylists(t.Context(), step.refresh)
		if !result.Enabled || len(result.Lists) != step.count || (err != nil) != step.wantError {
			t.Fatalf("step %d: catalog=%+v error=%v", i, result, err)
		}
	}
	if calls != 2 {
		t.Fatalf("got %d runner calls, want only 2 refreshes", calls)
	}
}
