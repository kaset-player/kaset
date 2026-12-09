package player

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

type commandFunc func(context.Context, ...any) (json.RawMessage, error)

func (f commandFunc) Command(ctx context.Context, args ...any) (json.RawMessage, error) {
	return f(ctx, args...)
}

func TestPlayerCommands(t *testing.T) {
	ctx := t.Context()
	want := [][]any{
		{"loadfile", "/tmp/example.wav", "replace"},
		{"set_property", "pause", true},
		{"get_property", "time-pos"},
	}
	p := New(commandFunc(func(gotCtx context.Context, args ...any) (json.RawMessage, error) {
		if gotCtx != ctx || len(want) == 0 || !slices.Equal(args, want[0]) {
			t.Fatalf("unexpected command: %v", args)
		}
		want = want[1:]
		return json.RawMessage("1.25"), nil
	}))
	if err := p.Load(ctx, "/tmp/example.wav"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetPaused(ctx, true); err != nil {
		t.Fatal(err)
	}
	if position, err := p.Position(ctx); err != nil || position != 1.25 {
		t.Fatalf("Position = %v, %v", position, err)
	}
	if len(want) != 0 {
		t.Fatalf("missing commands: %v", want)
	}
}

func TestPlayerIsSeekable(t *testing.T) {
	ctx := t.Context()
	p := New(commandFunc(func(gotCtx context.Context, args ...any) (json.RawMessage, error) {
		if gotCtx != ctx || !slices.Equal(args, []any{"get_property", "seekable"}) {
			t.Fatalf("unexpected command: %v", args)
		}
		return json.RawMessage("true"), nil
	}))
	seekable, err := p.IsSeekable(ctx)
	if err != nil || !seekable {
		t.Fatalf("IsSeekable = %t, %v", seekable, err)
	}
}
