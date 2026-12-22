package player

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

type commandFunc func(context.Context, ...any) (json.RawMessage, error)

func (f commandFunc) Command(ctx context.Context, args ...any) (json.RawMessage, error) {
	return f(ctx, args...)
}

func TestMPVPlayerCommandsAndRefreshState(t *testing.T) {
	ctx := t.Context()
	type step struct {
		want  []any
		reply string
	}
	steps := []step{
		{[]any{"loadfile", "/tmp/example.wav", "replace"}, `null`},
		{[]any{"set_property", "pause", true}, `null`},
		{[]any{"get_property", "time-pos"}, `1.25`},
		{[]any{"get_property", "pause"}, `true`},
		{[]any{"get_property", "seeking"}, `false`},
		{[]any{"get_property", "seekable"}, `true`},
		{[]any{"get_property", "duration"}, `180.5`},
	}
	p := newMPVWithConn(commandFunc(func(gotCtx context.Context, args ...any) (json.RawMessage, error) {
		if gotCtx != ctx || len(steps) == 0 || !slices.Equal(args, steps[0].want) {
			t.Fatalf("unexpected command: %v", args)
		}
		reply := steps[0].reply
		steps = steps[1:]
		return json.RawMessage(reply), nil
	}))
	if err := p.Load(ctx, "/tmp/example.wav"); err != nil {
		t.Fatal(err)
	}
	if err := p.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := p.RefreshState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Loaded || st.Position != 1.25 || !st.Paused || !st.Seekable || st.Duration != 180.5 {
		t.Fatalf("unexpected PlayerState: %+v", st)
	}
	if p.State() != st {
		t.Fatalf("cached State() = %+v, want %+v", p.State(), st)
	}
	if len(steps) != 0 {
		t.Fatalf("missing commands: %v", steps)
	}
}

func TestMPVLaunchArgsExternalAndLocalSafety(t *testing.T) {
	dir := t.TempDir()
	args, err := mpvLaunchArgs(Options{
		Video:    true,
		Position: 12.5,
		SyncRoom: true,
		External: true,
	}, dir)
	if err != nil {
		t.Fatalf("mpvLaunchArgs failed: %v", err)
	}
	for _, want := range []string{
		"--load-unsafe-playlists=no",
		"--ytdl=yes",
		"--script-opts-append=ytdl_hook-try_ytdl_first=yes",
		"--ytdl-raw-options=no-playlist=,ignore-config=",
		"--pause",
		"--keep-open=yes",
		"--start=12.500",
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing arg %q in %v", want, args)
		}
	}
	for _, arg := range args {
		if strings.Contains(arg, "cookies") || strings.HasPrefix(arg, "--ytdl-format=") {
			t.Fatalf("unexpected arg %q in external playback: %v", arg, args)
		}
	}

	localArgs, err := mpvLaunchArgs(Options{LocalOnly: true, Paused: true, Position: 10.5}, dir)
	if err != nil {
		t.Fatalf("mpvLaunchArgs local failed: %v", err)
	}
	for _, want := range []string{"--no-config", "--ytdl=no", "--load-unsafe-playlists=no", "--pause", "--start=10.500"} {
		if !slices.Contains(localArgs, want) {
			t.Fatalf("missing local safety arg %q in %v", want, localArgs)
		}
	}
	if slices.Contains(localArgs, "--ytdl=yes") {
		t.Fatalf("local playback must never enable ytdl: %v", localArgs)
	}
}
