package app

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/room"
)

type overlayTestConn struct {
	calls [][]any
}

func (c *overlayTestConn) Command(_ context.Context, args ...any) (json.RawMessage, error) {
	c.calls = append(c.calls, args)
	return nil, nil
}

func TestRoomChatOverlayShowsNewMessageForThreeSeconds(t *testing.T) {
	conn := &overlayTestConn{}
	playback := &Playback{player: player.New(conn)}
	var overlay roomChatOverlay
	now := time.Now()

	first := room.ChatMessage{ID: 1, Username: "Ada", Text: "Geçmiş"}
	overlay.observe([]room.ChatMessage{first}, false)
	overlay.observe([]room.ChatMessage{first}, true)
	overlay.show(t.Context(), playback, now)
	if len(conn.calls) != 0 {
		t.Fatal("history was shown")
	}

	latest := room.ChatMessage{ID: 2, Username: "Ada", Text: strings.Repeat("ş", 104)}
	overlay.observe([]room.ChatMessage{first, latest}, true)
	overlay.show(t.Context(), playback, now)
	want := []any{"raw", "show-text", "Ada: " + strings.Repeat("ş", 99) + "…", 3000}
	if len(conn.calls) != 1 || !reflect.DeepEqual(conn.calls[0], want) {
		t.Fatalf("unexpected mpv calls: %v", conn.calls)
	}

	overlay.observe([]room.ChatMessage{{ID: 3, Username: "Ada", Text: "İkinci"}}, true)
	overlay.show(t.Context(), playback, now.Add(time.Second))
	if len(conn.calls) != 1 {
		t.Fatal("existing notification was replaced early")
	}
	overlay.show(t.Context(), playback, now.Add(3*time.Second))
	if len(conn.calls) != 2 {
		t.Fatal("next message was not shown after the first one")
	}
}
