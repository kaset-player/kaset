package app

import (
	"context"

	"github.com/kaset-player/kaset/internal/core/room"
)

// RoomEventKind classifies an asynchronous room session update emitted by core.
type RoomEventKind string

const (
	// RoomEventStatus indicates a human-readable connection or playback status change.
	RoomEventStatus RoomEventKind = "status"
	// RoomEventState indicates a fresh synchronized room snapshot.
	RoomEventState RoomEventKind = "state"
	// RoomEventChat indicates newly observed room chat messages.
	RoomEventChat RoomEventKind = "chat"
)

// ChatMessage is one message in a listening room chat stream.
type ChatMessage = room.ChatMessage

// RoomEvent carries frontend-agnostic room updates over a plain Go channel.
type RoomEvent struct {
	Kind   RoomEventKind
	Status string
	State  RoomState
	Chat   []ChatMessage
}

// DownloadEvent carries frontend-agnostic download progress and completion over a plain Go channel.
type DownloadEvent struct {
	Input    string
	Progress string
	Path     string
	Done     bool
	Err      error
}

// FollowEvents runs a room session and streams status, state, and chat deltas to events.
func (s *RoomSession) FollowEvents(
	ctx context.Context,
	invite string,
	events chan<- RoomEvent,
	volumeChanges <-chan int,
	videoChanges <-chan bool,
	approvals <-chan string,
) error {
	var seenChatID uint64
	emit := func(ev RoomEvent) {
		if events == nil {
			return
		}
		select {
		case events <- ev:
		case <-ctx.Done():
		}
	}
	return s.Follow(
		ctx,
		invite,
		func(status string) {
			emit(RoomEvent{Kind: RoomEventStatus, Status: status})
		},
		func(state RoomState) {
			emit(RoomEvent{Kind: RoomEventState, State: state})
			var fresh []ChatMessage
			for _, msg := range state.Chat {
				if msg.ID > seenChatID {
					seenChatID = msg.ID
					fresh = append(fresh, msg)
				}
			}
			if len(fresh) > 0 {
				emit(RoomEvent{Kind: RoomEventChat, State: state, Chat: fresh})
			}
		},
		volumeChanges,
		videoChanges,
		approvals,
	)
}

// DownloadEvents downloads one track and streams progress/completion updates to events.
func (s *Service) DownloadEvents(ctx context.Context, input, format string, events chan<- DownloadEvent) (string, error) {
	emit := func(ev DownloadEvent) {
		if events == nil {
			return
		}
		select {
		case events <- ev:
		case <-ctx.Done():
		}
	}
	path, err := s.DownloadProgress(ctx, input, format, func(progress string) {
		emit(DownloadEvent{Input: input, Progress: progress})
	})
	emit(DownloadEvent{Input: input, Path: path, Done: true, Err: err})
	return path, err
}
