//go:build integration

package player

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestMPVPlayback(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()

	dir, err := os.MkdirTemp("", "kaset-mpv-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// A three-second, mono PCM WAV needs no media tools or audio device.
	const sampleRate = 8000
	const dataSize = 3 * sampleRate * 2
	wav := make([]byte, 44+dataSize)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:], 16)
	binary.LittleEndian.PutUint16(wav[20:], 1)
	binary.LittleEndian.PutUint16(wav[22:], 1)
	binary.LittleEndian.PutUint32(wav[24:], sampleRate)
	binary.LittleEndian.PutUint32(wav[28:], sampleRate*2)
	binary.LittleEndian.PutUint16(wav[32:], 2)
	binary.LittleEndian.PutUint16(wav[34:], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:], dataSize)
	path := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(path, wav, 0o600); err != nil {
		t.Fatal(err)
	}

	session, err := Start(ctx, filepath.Join(dir, "mpv.sock"), "--ao=null", "--no-ytdl")
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	p := New(session)
	if err := p.Load(ctx, path); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		position, err := p.Position(ctx)
		if err == nil && position > 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("playback did not start: %v", err)
		case <-ticker.C:
		}
	}

	if err := p.SetPaused(ctx, true); err != nil {
		t.Fatal(err)
	}
	before, err := p.Position(ctx)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	after, err := p.Position(ctx)
	if err != nil || math.Abs(before-after) > 0.01 {
		t.Fatalf("paused position: %f -> %f (%v)", before, after, err)
	}
	if err := p.SetPaused(ctx, false); err != nil {
		t.Fatal(err)
	}
	if err := session.Wait(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestMPVVideoPlaybackResumesPaused(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	dir := t.TempDir()
	clip := filepath.Join(dir, "test.mkv")
	cmd := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "lavfi", "-i",
		"color=c=blue:s=64x64:r=25:d=4", "-c:v", "ffv1", clip)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("video fixture: %v: %s", err, out)
	}
	controls, err := RoomControlArgs(dir)
	if err != nil {
		t.Fatal(err)
	}
	args := append(controls, "--vo=null", "--no-audio", "--no-ytdl", "--pause", "--start=1.5")
	session, err := StartVideo(ctx, filepath.Join(dir, "mpv.sock"), args...)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	p := New(session)
	if err := p.Load(ctx, clip); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTicker(25 * time.Millisecond)
	defer timer.Stop()
	for {
		pos, err := p.Position(ctx)
		data, videoErr := session.Command(ctx, "get_property", "vid")
		var video int
		if err == nil && pos >= 1.4 && videoErr == nil && json.Unmarshal(data, &video) == nil && video > 0 {
			if math.Abs(pos-1.5) > .15 {
				t.Fatalf("expected playback near 1.5s, got %f", pos)
			}
			if err := p.ShowText(ctx, "Ada: ${filename}", 3*time.Second); err != nil {
				t.Fatalf("mpv rejected the OSD command: %v", err)
			}
			for _, tc := range []struct{ key, action string }{{"SPACE", "toggle"}, {">", "next"}, {"<", "previous"}} {
				if _, err := session.Command(ctx, "keypress", tc.key); err != nil {
					t.Fatal(err)
				}
				select {
				case got := <-session.RoomControls():
					if got != tc.action {
						t.Fatalf("key %s: got %q, want %q", tc.key, got, tc.action)
					}
				case <-time.After(time.Second):
					t.Fatalf("key %s did not request a room action", tc.key)
				}
			}
			if _, err := session.Command(ctx, "cycle", "pause"); err != nil {
				t.Fatal(err)
			}
			if paused, err := p.IsPaused(ctx); err != nil || paused {
				t.Fatalf("mpv play/pause control: paused=%t err=%v", paused, err)
			}
			select {
			case <-session.Seeks():
			default:
			}
			if _, err := session.Command(ctx, "seek", 65, "absolute-percent+exact"); err != nil {
				t.Fatal(err)
			}
			select {
			case <-session.Seeks():
			case <-time.After(time.Second):
				t.Fatal("mpv seek bar command did not emit a seek event")
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("video did not load at resume position: %v, video: %s (%v)", err, data, videoErr)
		case <-timer.C:
		}
	}
}
