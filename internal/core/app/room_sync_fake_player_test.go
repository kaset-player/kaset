package app

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func TestRoomPlaybackSyncWithFakePlayer(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp+"/config")
	t.Setenv("XDG_DATA_HOME", tmp+"/data")
	t.Setenv("XDG_CACHE_HOME", tmp+"/cache")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	var mu sync.Mutex
	var commands []room.Command
	serverState := RoomState{
		Video:          "dQw4w9WgXcQ",
		Title:          "Test Song",
		TrackSequence:  1,
		Revision:       1,
		Position:       0,
		Paused:         false,
		Owner:          true,
		CanControl:     true,
		QueueSupported: true,
		ReadyGate:      true,
		Gate:           &room.Gate{Ready: 0, Total: 2, ExpiresIn: 5.0},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodPost {
			var cmd room.Command
			if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
				t.Errorf("decode command: %v", err)
			}
			commands = append(commands, cmd)
			if cmd.Action == "pause" {
				serverState.Paused = true
				serverState.Revision++
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(serverState)
	}))
	defer srv.Close()

	token := strings.Repeat("A", 43)
	invite := strings.Replace(srv.URL, "http://127.0.0.1", "http://localhost", 1) + room.Endpoint + "#" + token
	client, err := room.Join(invite)
	if err != nil {
		t.Fatal(err)
	}

	var activeFake *player.FakePlayer
	svc := New(youtube.New(nil))
	svc.SetPlayerStarter(func(_ context.Context, opts player.Options) (player.Player, error) {
		activeFake = player.NewFake(opts)
		return activeFake, nil
	})

	var rp roomPlayback
	defer rp.close()
	var cache *roomAudioCache

	// 1. Initial sync while ReadyGate is open: starts FakePlayer paused, sends ready + duration, shows OSD.
	mu.Lock()
	st1 := serverState
	mu.Unlock()
	if err := rp.sync(context.Background(), svc, client, cache, st1, 80, true, func(string) {}); err != nil {
		t.Fatalf("initial sync failed: %v", err)
	}
	if activeFake == nil {
		t.Fatal("expected FakePlayer to be started")
	}
	pState := activeFake.State()
	if !pState.Paused || pState.Volume != 80 || !strings.Contains(pState.Source, "dQw4w9WgXcQ") {
		t.Fatalf("unexpected FakePlayer state during gate: %+v", pState)
	}
	if len(activeFake.OSDMessages()) == 0 {
		t.Fatal("expected ReadyGate OSD text on video FakePlayer")
	}

	mu.Lock()
	sawReady := false
	sawDuration := false
	for _, cmd := range commands {
		if cmd.Action == "ready" && cmd.Sequence == 1 {
			sawReady = true
		}
		if cmd.Action == "duration" {
			sawDuration = true
		}
	}
	// 2. Release gate and advance room timeline to 14.0s -> FakePlayer seeks and unpauses.
	serverState.Gate = nil
	serverState.Position = 14.0
	serverState.Revision = 2
	st2 := serverState
	mu.Unlock()

	if !sawReady || !sawDuration {
		t.Fatalf("expected ready and duration commands, got %+v", commands)
	}

	if err := rp.sync(context.Background(), svc, client, cache, st2, 80, true, func(string) {}); err != nil {
		t.Fatalf("post-gate sync failed: %v", err)
	}
	pState = activeFake.State()
	if pState.Paused || math.Abs(pState.Position-14.0) > 0.01 {
		t.Fatalf("expected unpaused playback at 14.0s, got %+v", pState)
	}

	// 3. Emit video window toggle event from FakePlayer -> forwards pause command to room server.
	activeFake.Emit(player.PlayerEvent{Kind: player.EventControl, Control: "toggle"})
	// Wait briefly for demux goroutine in Playback to route EventControl.
	for range 100 {
		updated, _ := rp.applyLocalControl(context.Background(), client, st2, true, func(string) {})
		if updated.Paused {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("expected EventControl toggle from FakePlayer to pause room")
}
