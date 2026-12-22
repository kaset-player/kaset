package tui

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

type roomPlaylistOperation struct {
	cancel context.CancelFunc
}

type roomPlaylistProgress struct {
	operation     *roomPlaylistOperation
	authenticated bool
}

type roomPlaylistResult struct {
	operation     *roomPlaylistOperation
	result        roomQueueResult
	authenticated bool
}

func (m *dashboard) queueRoomPlaylist(input string, after *string) tea.Cmd {
	if m.room.playlistOperation != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(m.room.ctx)
	operation := &roomPlaylistOperation{cancel: cancel}
	m.room.playlistOperation = operation
	m.room.playlistResolving = true
	m.room.playlistStatus = i18n.T("tui.room_playlist_resolving")
	id, invite, send := m.room.id, m.room.invite, m.send
	return func() tea.Msg {
		defer cancel()
		authenticated := false
		err := m.svc.QueueRoomPlaylist(ctx, invite, input, after, func(usedSession bool) {
			authenticated = usedSession
			if send != nil {
				send(roomPlaylistProgress{operation, usedSession})
			}
		})
		return roomPlaylistResult{operation, roomQueueResult{id, after, err}, authenticated}
	}
}

func (m *dashboard) updateRoomQueue(msg roomQueueResult) {
	if msg.id != m.room.id || m.room.cancel == nil {
		return
	}
	switch {
	case errors.Is(msg.err, context.Canceled):
		m.room.status = i18n.T("tui.room_playlist_canceled")
	case msg.err != nil:
		m.room.status = msg.err.Error()
	default:
		m.room.status = i18n.T("tui.room_added")
		if m.room.insertAfter == msg.after {
			m.room.insertAfter = nil
		}
	}
	if m.tab != roomTab {
		m.status = m.room.status
	}
}

func isRoomPlaylist(input string) bool {
	_, err := youtube.PlaylistID(input)
	return err == nil
}
