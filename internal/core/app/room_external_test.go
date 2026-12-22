package app

import (
	"context"
	"encoding/json"
	"errors"
	serverroom "github.com/kaset-player/kaset-server/room"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func TestPlaybackLaunchArgsExternalSafety(t *testing.T) {
	dir := t.TempDir()
	args, err := playbackLaunchArgs(config.Settings{}, PlaybackMode{Video: true, Position: 12.5}, true, true, dir)
	if err != nil {
		t.Fatalf("playbackLaunchArgs failed: %v", err)
	}
	for _, want := range []string{"--load-unsafe-playlists=no", "--ytdl=yes", "--script-opts-append=ytdl_hook-try_ytdl_first=yes", "--ytdl-raw-options=no-playlist=,ignore-config=", "--pause", "--keep-open=yes", "--start=12.500"} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing arg %q in %v", want, args)
		}
	}
	for _, arg := range args {
		if strings.Contains(arg, "cookies") || strings.HasPrefix(arg, "--ytdl-format=") {
			t.Fatalf("unexpected arg %q in external playback: %v", arg, args)
		}
	}
}

func TestIsExternalSourceAllowed(t *testing.T) {
	never := func(string) (bool, error) { return false, nil }
	always := func(string) (bool, error) { return true, nil }
	failing := func(string) (bool, error) { return false, errors.New("read failed") }

	if !isExternalSourceAllowed("", "", never) {
		t.Fatal("empty source should be allowed")
	}
	if !isExternalSourceAllowed("https://example.com/a", "https://example.com/a", never) {
		t.Fatal("session-approved source should be allowed")
	}
	if !isExternalSourceAllowed("https://example.com/a", "", always) {
		t.Fatal("locally trusted source should be allowed")
	}
	if isExternalSourceAllowed("https://example.com/a", "", never) {
		t.Fatal("untrusted source should be blocked")
	}
	if isExternalSourceAllowed("https://example.com/a", "", failing) {
		t.Fatal("trust check error should fail closed")
	}
}

func TestQueueExternalRoomTrackWithOldAndNewServers(t *testing.T) {
	ctx := context.Background()
	allowHost := func(context.Context, string) error { return nil }
	simOK := func(_ context.Context, raw string) (string, error) { return raw, nil }

	// Simulation failure prevents queuing before contacting server.
	err := queueExternalRoomTrackWith(ctx, "https://localhost/rooms/v1/abc", "https://example.com/a", nil, allowHost, func(context.Context, string) (string, error) {
		return "", errors.New("sim failed")
	})
	if err == nil || !strings.Contains(err.Error(), "sim failed") {
		t.Fatalf("expected simulation error, got: %v", err)
	}

	// Redirect to private host is rejected.
	err = queueExternalRoomTrackWith(ctx, "https://localhost/rooms/v1/abc", "https://example.com/a", nil, func(_ context.Context, raw string) error {
		if strings.Contains(raw, "internal.example") {
			return errors.New("private host")
		}
		return nil
	}, func(context.Context, string) (string, error) {
		return "https://internal.example/v", nil
	})
	if err == nil || !strings.Contains(err.Error(), "private host") {
		t.Fatalf("expected redirect host rejection, got: %v", err)
	}

	// Old server without ExternalMedia=true returns upgrade error.
	r, err := serverroom.New("-JdkeI1xDJk")
	if err != nil {
		t.Fatal(err)
	}
	oldServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"video":"-JdkeI1xDJk","revision":1,"external_media":false}`))
	}))
	defer oldServer.Close()
	_, oldInvite := r.Links("http://" + strings.TrimPrefix(oldServer.URL, "http://"))
	oldInvite = strings.Replace(oldInvite, "http://127.0.0.1", "http://localhost", 1)
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	if err := queueExternalRoomTrackWith(ctx, oldInvite, "https://example.com/a", nil, allowHost, simOK); err == nil || !strings.Contains(err.Error(), "update") {
		t.Fatalf("expected upgrade error on old server, got: %v", err)
	}

	// New server accepts the external track.
	newServer := httptest.NewServer(r)
	defer newServer.Close()
	_, newInvite := r.Links("http://" + strings.TrimPrefix(newServer.URL, "http://"))
	newInvite = strings.Replace(newInvite, "http://127.0.0.1", "http://localhost", 1)
	if err := queueExternalRoomTrackWith(ctx, newInvite, "https://example.com/a", nil, allowHost, simOK); err != nil {
		t.Fatalf("expected queueExternalRoomTrackWith to succeed on new server, got: %v", err)
	}
	res := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, room.Endpoint, nil)
	_, hostToken, _ := strings.Cut(newInvite, "#")
	req.Header.Set("Authorization", "Bearer "+hostToken)
	req.Header.Set("X-Kaset-External-Media", "1")
	r.ServeHTTP(res, req)
	var state room.State
	if err := json.NewDecoder(res.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if len(state.Queue) != 1 || state.Queue[0].Source != "https://example.com/a" {
		t.Fatalf("unexpected room queue: %+v", state.Queue)
	}
}

func TestServiceTrustExternalMedia(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	svc := New(youtube.New(nil))
	if err := svc.TrustExternalMedia(context.Background(), "file:///etc/passwd"); err == nil {
		t.Fatal("expected invalid URL to be rejected")
	}
	if err := svc.TrustExternalMedia(context.Background(), "https://example.com/clip"); err != nil {
		t.Fatalf("TrustExternalMedia failed: %v", err)
	}
	if !svc.IsTrustedExternalMedia("https://example.com/clip") {
		t.Fatal("expected clip to be trusted")
	}
}
