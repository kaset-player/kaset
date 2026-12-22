package app

import (
	"context"
	"errors"
	"os"
	"testing"
)

func TestRoomAudioCacheKeepsPreviousAndNext(t *testing.T) {
	ctx := t.Context()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	cache := newRoomAudioCache()
	if cache == nil {
		t.Fatal("could not create a room audio cache")
	}
	t.Cleanup(cache.close)
	cache.fetch = func(_ context.Context, id, path string) error {
		return os.WriteFile(path, []byte(id), 0o600)
	}
	const first = "aaaaaaaaaaa"
	const second = "bbbbbbbbbbb"
	const third = "ccccccccccc"
	const fourth = "ddddddddddd"

	cache.sync(ctx, first, "", second)
	<-cache.active.done
	cache.sync(ctx, first, "", second)
	if cache.path(second) == "" {
		t.Fatal("next track was not ready")
	}
	cache.sync(ctx, second, first, third)
	<-cache.active.done
	cache.sync(ctx, second, first, third)
	if cache.path(third) == "" {
		t.Fatal("new next track was not ready")
	}
	<-cache.active.done
	cache.sync(ctx, second, first, third)
	stalePath := cache.path(first)
	if stalePath == "" || cache.path(second) == "" {
		t.Fatal("missing current or previous cached audio")
	}
	cache.sync(ctx, third, second, fourth)
	if cache.path(first) != "" {
		t.Fatal("distant track was retained")
	}
	if _, err := os.Stat(stalePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("distant cached file was not removed: %v", err)
	}
	dir := cache.dir
	cache.close()
	cache.active = nil
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cache directory was not removed: %v", err)
	}
}
