//go:build integration

package player

import (
	"context"
	"encoding/binary"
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

	dir := t.TempDir()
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

	p, err := StartMPV(ctx, Options{
		RuntimeDir: dir,
		LocalOnly:  true,
		ExtraArgs:  []string{"--ao=null"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()

	if err := p.Load(ctx, path); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		st, err := p.RefreshState(ctx)
		if err == nil && st.Position > 0 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("playback did not start: %v", err)
		case <-ticker.C:
		}
	}

	if err := p.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	before, err := p.RefreshState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	after, err := p.RefreshState(ctx)
	if err != nil || math.Abs(before.Position-after.Position) > 0.01 {
		t.Fatalf("paused position: %f -> %f (%v)", before.Position, after.Position, err)
	}
	if err := p.Play(ctx); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case ev, ok := <-p.Events():
			if !ok {
				t.Fatal("events closed before EventEnded")
			}
			if ev.Kind == EventEnded {
				if ev.Err != nil {
					t.Fatal(ev.Err)
				}
				return
			}
		}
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
	p, err := StartMPV(ctx, Options{
		RuntimeDir: dir,
		Video:      true,
		Paused:     true,
		SyncRoom:   true,
		Position:   1.5,
		ExtraArgs:  []string{"--vo=null", "--no-audio", "--no-ytdl"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	mpvPlayer := p.(*MPVPlayer)

	if err := p.Load(ctx, clip); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTicker(25 * time.Millisecond)
	defer timer.Stop()
	for {
		st, err := p.RefreshState(ctx)
		if err == nil && st.Position >= 1.4 && st.Seekable {
			if math.Abs(st.Position-1.5) > .15 {
				t.Fatalf("expected playback near 1.5s, got %f", st.Position)
			}
			if err := p.ShowText(ctx, "Ada: ${filename}", 3*time.Second); err != nil {
				t.Fatalf("mpv rejected the OSD command: %v", err)
			}
			for _, tc := range []struct{ key, action string }{{"SPACE", "toggle"}, {">", "next"}, {"<", "previous"}} {
				if _, err := mpvPlayer.session.Command(ctx, "keypress", tc.key); err != nil {
					t.Fatal(err)
				}
				deadline := time.After(time.Second)
				matched := false
				for !matched {
					select {
					case ev := <-p.Events():
						if ev.Kind == EventControl {
							if ev.Control != tc.action {
								t.Fatalf("key %s: got %q, want %q", tc.key, ev.Control, tc.action)
							}
							matched = true
						}
					case <-deadline:
						t.Fatalf("key %s did not request a room action", tc.key)
					}
				}
			}
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("video did not load at resume position: %v", err)
		case <-timer.C:
		}
	}
}
