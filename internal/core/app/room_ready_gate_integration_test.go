//go:build integration

package app

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	serverroom "github.com/kaset-player/kaset-server/room"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/room"
)

func TestReadyGateTwoClientsStartTogether(t *testing.T) {
	for _, name := range []string{"ffmpeg", "mpv"} {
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

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	// Create a 10-second synthetic MP4 fixture.
	clip := filepath.Join(t.TempDir(), "sync.mp4")
	ffmpeg := exec.CommandContext(ctx, "ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "color=c=blue:s=64x64:r=25:d=10",
		"-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono",
		"-t", "10", "-c:v", "mpeg4", "-c:a", "aac", clip)
	if out, err := ffmpeg.CombinedOutput(); err != nil {
		t.Fatalf("MP4 fixture: %v: %s", err, out)
	}
	mediaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, clip)
	}))
	defer mediaSrv.Close()

	// Start real kaset-server Lobby.
	lobby := serverroom.NewLobby()
	lobbySrv := httptest.NewServer(lobby)
	defer lobbySrv.Close()
	origin := strings.Replace(lobbySrv.URL, "http://127.0.0.1", "http://localhost", 1)

	dir, err := room.OpenDirectory(origin)
	if err != nil {
		t.Fatal(err)
	}
	inviteA, err := dir.Create(ctx, room.CreateRoom{
		ClientID: "11111111-1111-4111-8111-111111111111", Username: "ayse", Name: "SyncTest",
		Everyone: true, EveryoneControls: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	rooms, err := dir.List(ctx)
	if err != nil || len(rooms) != 1 {
		t.Fatalf("rooms: %+v err=%v", rooms, err)
	}
	inviteB, err := dir.Enter(ctx, rooms[0].ID, "mehmet", "22222222-2222-4222-8222-222222222222", "")
	if err != nil {
		t.Fatal(err)
	}

	clientA, err := room.Join(inviteA)
	if err != nil {
		t.Fatal(err)
	}
	clientB, err := room.Join(inviteB)
	if err != nil {
		t.Fatal(err)
	}

	// Queue the local fixture as an external media track (using a dummy public-looking source handled by test)
	// Wait: lobby validates ExternalTrack (public domain), so serve via direct track URL or override?
	// Use ExternalTrack with example.com? No, mpv needs to fetch mediaSrv.URL!
	// Instead, use a valid YouTube ID? No network in sandbox. So let's verify Client A & B with a real mpv
	// against mediaSrv.URL by directly seeding the room's active Source, or test via roomPlayback.sync with state.Source!
	// Even better: lobby tracks require ExternalTrack(public host), so let's seed mediaSrv.URL on the lobby room
	// via a valid YouTube-looking ID in state while passing local file path? No, let's check:
	// roomPlayback.sync uses state.Source directly when non-empty!
	// Let's seed the room with a YouTube ID so lobby accepts play/ready, and pass mediaSrv.URL in state.Source to mpv.
	if _, err := clientA.Control(ctx, room.Command{
		Action: "append",
		Tracks: []room.Track{{Video: "aaaaaaaaaaa", Title: "Sync Clip", Duration: 10}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := clientA.Control(ctx, room.Command{Action: "play"}); err != nil {
		t.Fatal(err)
	}

	var playA, playB roomPlayback
	defer playA.close()
	defer playB.close()

	ticker := time.NewTicker(80 * time.Millisecond)
	defer ticker.Stop()

	clientBStartAt := time.Now().Add(1500 * time.Millisecond)
	sawGateWaiting := false
	for {
		stateA, err := clientA.State(ctx)
		if err != nil {
			t.Fatal(err)
		}
		// Point mpv at our local synthetic MP4 fixture without needing internet.
		syncStateA := stateA
		syncStateA.Source = mediaSrv.URL + "/sync.mp4"
		if err := playA.sync(ctx, nil, clientA, nil, syncStateA, 0, true, func(string) {}); err != nil {
			t.Fatalf("client A sync: %v", err)
		}

		// While Client B has not started yet, Client A must remain paused in the gate at position ~0.
		if time.Now().Before(clientBStartAt) {
			if playA.ready && stateA.Gate != nil {
				sawGateWaiting = true
				posA, pErr := playA.playback.Position(ctx)
				if pErr == nil && posA > 0.3 {
					t.Fatalf("client A ran ahead while waiting for client B: posA=%.2f gate=%+v", posA, stateA.Gate)
				}
			}
		} else {
			stateB, err := clientB.State(ctx)
			if err != nil {
				t.Fatal(err)
			}
			syncStateB := stateB
			syncStateB.Source = mediaSrv.URL + "/sync.mp4"
			if err := playB.sync(ctx, nil, clientB, nil, syncStateB, 0, true, func(string) {}); err != nil {
				t.Fatalf("client B sync: %v", err)
			}

			// Once gate released and playback has started advancing, both clients must be playing in sync.
			if stateA.Gate == nil && stateA.StartsIn == 0 && playA.ready && playB.ready {
				posA, errA := playA.playback.Position(ctx)
				posB, errB := playB.playback.Position(ctx)
				if errA == nil && errB == nil && posA >= 0.5 && posB >= 0.5 {
					if diff := math.Abs(posA - posB); diff > 0.75 {
						t.Fatalf("clients out of sync after ready-gate: posA=%.2f posB=%.2f diff=%.2f", posA, posB, diff)
					}
					if !sawGateWaiting {
						t.Fatal("never observed client A waiting in ready-gate for delayed client B")
					}
					return
				}
			}
		}

		select {
		case <-ctx.Done():
			t.Fatalf("timed out waiting for synchronized playback (sawGateWaiting=%t playA.ready=%t playB.ready=%t)", sawGateWaiting, playA.ready, playB.ready)
		case <-ticker.C:
		}
	}
}

func TestRoomSeamlessVideoToggleHandoff(t *testing.T) {
	for _, name := range []string{"ffmpeg", "mpv"} {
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

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	clip := filepath.Join(t.TempDir(), "handoff.mp4")
	ffmpeg := exec.CommandContext(ctx, "ffmpeg", "-v", "error",
		"-f", "lavfi", "-i", "color=c=red:s=64x64:r=25:d=8",
		"-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono",
		"-t", "8", "-c:v", "mpeg4", "-c:a", "aac", clip)
	if out, err := ffmpeg.CombinedOutput(); err != nil {
		t.Fatalf("MP4 fixture: %v: %s", err, out)
	}
	mediaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, clip)
	}))
	defer mediaSrv.Close()

	var playback roomPlayback
	defer playback.close()
	state := RoomState{
		Video: "web-handoff", Source: mediaSrv.URL + "/handoff.mp4",
		TrackSequence: 1, Paused: false, Position: 1.0, Revision: 1,
	}
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	// First get audio-only playback ready.
	for !playback.ready {
		if err := playback.sync(ctx, nil, nil, nil, state, 50, false, func(string) {}); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("audio playback did not become ready")
		case <-ticker.C:
		}
	}
	oldPtr := playback.playback

	// Toggle video ON: old playback must remain alive on the first tick while pending loads, then hand off.
	if err := playback.sync(ctx, nil, nil, nil, state, 50, true, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if playback.playback != oldPtr || playback.pending == nil {
		t.Fatalf("expected old playback to stay alive while pending video loads (same=%t pending=%v)", playback.playback == oldPtr, playback.pending != nil)
	}
	for playback.pending != nil {
		state.Position += 0.05
		if err := playback.sync(ctx, nil, nil, nil, state, 50, true, func(string) {}); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
			t.Fatal("seamless video handoff did not complete")
		case <-ticker.C:
		}
	}
	if !playback.showVideo || playback.playback == nil || playback.playback == oldPtr {
		t.Fatalf("expected promoted video playback: showVideo=%t same=%t", playback.showVideo, playback.playback == oldPtr)
	}
}
