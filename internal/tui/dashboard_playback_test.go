package tui

import (
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/youtube"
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

func TestToggleVideoSeamlessHandoffKeepsOldPlaybackAlive(t *testing.T) {
	oldCanceled := false
	oldPlayback := &app.Playback{}
	newPlayback := &app.Playback{}
	m := &dashboard{
		ctx:        t.Context(),
		current:    youtube.Result{ID: "aaaaaaaaaaa"},
		playing:    oldPlayback,
		playID:     1,
		playSeq:    1,
		playCancel: func() { oldCanceled = true },
		position:   15,
	}

	cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	if cmd == nil || !m.showVideo || oldCanceled || m.playing != oldPlayback || m.handoffCancel == nil {
		t.Fatalf("handoff should keep old playback alive while loading: canceled=%t playing=%v handoff=%v", oldCanceled, m.playing, m.handoffCancel != nil)
	}

	// Failure keeps old playback running.
	_, _ = m.Update(handoffFailedMsg{handoffID: m.handoffID})
	if oldCanceled || m.playing != oldPlayback {
		t.Fatal("failed handoff should not kill old playback")
	}

	// Retry handoff and complete it: old playback is closed only when new playback is ready.
	_ = m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	newCanceled := false
	_, _ = m.Update(handoffReadyMsg{
		handoffID: m.handoffID,
		oldPlayID: 1,
		newPlayID: m.playSeq,
		p:         newPlayback,
		cancel:    func() { newCanceled = true },
	})
	if !oldCanceled || newCanceled || m.playing != newPlayback || m.playID != m.playSeq {
		t.Fatalf("handoff promotion failed: oldCanceled=%t newCanceled=%t playID=%d", oldCanceled, newCanceled, m.playID)
	}
}
