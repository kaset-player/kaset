package app

import (
	"context"
	"time"

	"github.com/kaset-player/kaset/internal/core/room"
)

const (
	chatOverlayDuration   = 3 * time.Second
	systemOverlayDuration = 8 * time.Second
	chatOverlayTextLimit  = 100
)

type roomChatOverlay struct {
	seen    uint64
	next    time.Time
	pending room.ChatMessage
}

func (o *roomChatOverlay) observe(messages []room.ChatMessage, active bool) {
	for _, message := range messages {
		if message.ID > o.seen {
			o.seen = message.ID
			o.pending = message
		}
	}
	if !active {
		o.pending = room.ChatMessage{}
		o.next = time.Time{}
	}
}

func (o *roomChatOverlay) show(ctx context.Context, playback *Playback, now time.Time) {
	if o.pending.ID == 0 || playback == nil || now.Before(o.next) {
		return
	}
	message := o.pending
	o.pending = room.ChatMessage{}
	text := message.Text
	if runes := []rune(text); len(runes) > chatOverlayTextLimit {
		text = string(runes[:chatOverlayTextLimit-1]) + "…"
	}
	request, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	dur := chatOverlayDuration
	if message.System {
		dur = systemOverlayDuration
	}
	if playback.player.ShowText(request, message.Username+": "+text, dur) == nil {
		o.next = now.Add(dur)
	}
}
