package youtube

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

func TestAccountPlaylists(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	data, err := os.ReadFile("testdata/account_playlists_flat.json")
	if err != nil {
		t.Fatal(err)
	}
	profile := "firefox:/example/Zen Profile"
	client := New(runnerFunc(func(_ context.Context, args ...string) ([]byte, error) {
		want := []string{"--ignore-config", "--no-cache-dir", "--cookies-from-browser", profile, "--flat-playlist", "-J", "--", "https://www.youtube.com/feed/playlists"}
		if !slices.Equal(args, want) {
			t.Fatalf("wrong arguments: %v", args)
		}
		return data, nil
	}))
	lists, err := client.AccountPlaylists(t.Context(), profile)
	if err != nil || !slices.Equal(lists, []AccountPlaylist{{"LL", "Liked Videos"}, {"WL", "Watch Later"}, {"PLsynthetic1", "Örnek liste"}}) {
		t.Fatalf("lists = %v, error = %v", lists, err)
	}
}

func TestAccountPlaylistTracks(t *testing.T) {
	fail := false
	client := New(runnerFunc(func(_ context.Context, args ...string) ([]byte, error) {
		if args[len(args)-1] != "https://www.youtube.com/playlist?list=WL" {
			t.Fatal(args)
		}
		if fail {
			return nil, errors.New("credential-shaped diagnostic")
		}
		return []byte(`{"entries":[]}`), nil
	}))
	list, err := client.AccountPlaylistTracks(t.Context(), "firefox", "WL")
	if err != nil || list.ID != "WL" || len(list.Entries) != 0 {
		t.Fatalf("list = %v, error = %v", list, err)
	}
	fail = true
	_, err = client.AccountPlaylistTracks(t.Context(), "firefox", "WL")
	if !errors.Is(err, ErrAccountPlaylists) || strings.Contains(err.Error(), "credential-shaped") {
		t.Fatalf("unexpected error: %v", err)
	}
}
