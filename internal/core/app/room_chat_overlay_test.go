package app

import (
	"strings"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/room"
)

func TestRoomChatOverlayShowsNewMessageForThreeSeconds(t *testing.T) {
	fake := player.NewFake(player.Options{Video: true})
	playback := newPlayback(fake)
	defer playback.Close()
	var overlay roomChatOverlay
	now := time.Now()

	first := room.ChatMessage{ID: 1, Username: "Ada", Text: "Geçmiş"}
	overlay.observe([]room.ChatMessage{first}, false)
	overlay.observe([]room.ChatMessage{first}, true)
	overlay.show(t.Context(), playback, now)
	if len(fake.OSDMessages()) != 0 {
		t.Fatal("history was shown")
	}

	latest := room.ChatMessage{ID: 2, Username: "Ada", Text: strings.Repeat("ş", 104)}
	overlay.observe([]room.ChatMessage{first, latest}, true)
	overlay.show(t.Context(), playback, now)
	want := player.OSDMessage{Text: "Ada: " + strings.Repeat("ş", 99) + "…", Duration: 3 * time.Second}
	msgs := fake.OSDMessages()
	if len(msgs) != 1 || msgs[0] != want {
		t.Fatalf("unexpected OSD calls: %v", msgs)
	}

	overlay.observe([]room.ChatMessage{{ID: 3, Username: "Ada", Text: "İkinci"}}, true)
	overlay.show(t.Context(), playback, now.Add(time.Second))
	if len(fake.OSDMessages()) != 1 {
		t.Fatal("existing notification was replaced early")
	}
	overlay.show(t.Context(), playback, now.Add(3*time.Second))
	if len(fake.OSDMessages()) != 2 {
		t.Fatal("next message was not shown after the first one")
	}
}
