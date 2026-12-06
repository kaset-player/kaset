package tui

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/player"
	"github.com/kaset-player/kaset/internal/youtube"
)

func TestDashboardSkipsUnavailableTracksWithoutRepeatingForever(t *testing.T) {
	first := youtube.Result{ID: "aaaaaaaaaaa", Title: "First"}
	last := youtube.Result{ID: "bbbbbbbbbbb", Title: "Last"}
	m := &dashboard{ctx: t.Context()}
	m.queue.Replace([]youtube.Result{first, last}, 0)
	m.queue.CycleRepeat()
	m.queue.CycleRepeat()
	m.start(first)
	_, cmd := m.Update(endedMsg{id: m.playID, err: player.ErrMediaUnavailable})
	if cmd == nil || m.current != last {
		t.Fatalf("failed track was not skipped: %v", m.current)
	}
	_, cmd = m.Update(endedMsg{id: m.playID, err: player.ErrMediaUnavailable})
	if cmd != nil || m.current.ID != "" {
		t.Fatal("all-failed queue wrapped indefinitely")
	}
	m.start(first)
	_, cmd = m.Update(endedMsg{id: m.playID, err: errors.New("player unavailable")})
	if cmd != nil {
		t.Fatal("player startup failure should not skip the queue")
	}
}

func TestToggleVideoPreservesLocalPlaybackAndSendsRoomPreference(t *testing.T) {
	m := &dashboard{ctx: t.Context(), current: youtube.Result{ID: "aaaaaaaaaaa"}, position: 42, paused: true}
	defer func() {
		if m.playCancel != nil {
			m.playCancel()
		}
	}()
	cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	if cmd == nil || !m.showVideo || m.position != 42 || !m.paused || m.current.ID != "aaaaaaaaaaa" {
		t.Fatalf("toggle did not retain current track, position and pause state")
	}

	m.room.video = make(chan bool, 1)
	m.room.video <- true
	id := m.playID
	if cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}}); cmd != nil || m.showVideo || <-m.room.video || m.playID != id {
		t.Fatal("room mode should only send the latest local video preference")
	}
}
