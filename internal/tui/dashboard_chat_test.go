package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/room"
)

func TestRoomChatLayoutAndUnread(t *testing.T) {
	i18n.Set("tr")
	t.Cleanup(func() { i18n.Set("auto") })
	m := &dashboard{tab: roomTab, width: 80, height: 24}
	m.room.cancel = func() {}
	m.room.status = "Oda olayı"
	state := app.RoomState{ChatVersion: 2, Chat: []room.ChatMessage{
		{ID: 7, Username: "Ada", Text: "Önceki mesaj", SentAt: time.Now()},
	}}
	m.updateRoomChat(state)
	m.room.state = state
	if strings.Contains(m.View(), "Sohbet (") {
		t.Fatal("initial history incorrectly counted as unread")
	}
	state.Chat = append(state.Chat, room.ChatMessage{ID: 8, Username: "Deniz", Text: "Yeni mesaj", SentAt: time.Now()})
	m.updateRoomChat(state)
	m.room.state = state
	view := m.View()
	if !strings.Contains(view, "Sohbet (1)") || strings.Index(view, "Olaylar") > strings.Index(view, "Oda olayı") {
		t.Fatalf("unread counter or events ordering: %s", view)
	}
	m.chatKey("t")
	view = m.View()
	if !strings.Contains(view, "Deniz: Yeni mesaj") || !strings.Contains(view, "Ada: Önceki mesaj") ||
		strings.Contains(view, "Sohbet (") || strings.Count(view, "\n") != 23 {
		t.Fatalf("chat view: %s", view)
	}
}

func TestRoomShortcutsFollowActivePanel(t *testing.T) {
	i18n.Set("tr")
	t.Cleanup(func() { i18n.Set("auto") })
	m := &dashboard{tab: roomTab, width: 80, height: 24}
	m.room.cancel = func() {}
	m.room.state = app.RoomState{ChatVersion: 2, Owner: true}
	m.room.status = "Oda olayı"
	view := m.View()
	for _, tip := range []string{"? Yardım", "p Playlist", "b Önceki", "z Temizle", "t Aç"} {
		if !strings.Contains(view, tip) {
			t.Errorf("room shortcuts missing %q at 80 columns", tip)
		}
	}
	m.chatKey("t")
	view = m.View()
	if !strings.Contains(view, "Enter Mesaj yaz") || !strings.Contains(view, "PgUp/PgDn Geçmiş") ||
		!strings.Contains(view, "Oda olayı") || !strings.Contains(view, "p Playlist") {
		t.Fatalf("unexpected chat shortcuts: %s", view)
	}
	m.chatKey("enter")
	if view = m.View(); !strings.Contains(view, "Enter Gönder · Esc İptal") || !strings.Contains(view, "Oda olayı") || m.promptAction == nil {
		t.Fatalf("compose controls missing: %s", view)
	}
}

func TestRoomChatColumnAdaptsToTerminalWidth(t *testing.T) {
	i18n.Set("tr")
	t.Cleanup(func() { i18n.Set("auto") })
	m := &dashboard{tab: roomTab, height: 24, width: 120}
	m.room.cancel = func() {}
	m.room.chatOpen = true
	m.room.status = "Oda olayı"
	m.room.state = app.RoomState{
		ChatVersion: 2,
		Video:       "aaaaaaaaaaa", Title: "Oda parçası",
		Chat: []room.ChatMessage{{ID: 1, Username: "Ada", Text: "Sohbet mesajı"}},
	}
	wide := m.View()
	if !strings.Contains(wide, "│") || !strings.Contains(wide, "Sohbet mesajı") ||
		!strings.Contains(wide, "Oda olayı") || !strings.Contains(wide, "Oda parçası") || strings.Count(wide, "\n") != 23 {
		t.Fatalf("missing room or chat column: %s", wide)
	}
	m.width = 80
	narrow := m.View()
	if strings.Contains(narrow, "│") || !strings.Contains(narrow, "Sohbet mesajı") ||
		strings.Count(narrow, "\n") != 23 {
		t.Fatalf("chat should remain available below room content: %s", narrow)
	}
}

func TestRoomChatInputStaysAtBottomOfColumn(t *testing.T) {
	i18n.Set("tr")
	t.Cleanup(func() { i18n.Set("auto") })
	m := &dashboard{tab: roomTab, width: 120, height: 24}
	m.room.cancel = func() {}
	m.room.chatOpen = true
	m.room.state = app.RoomState{ChatVersion: 2}
	bottom := m.height - 4
	lines := strings.Split(m.View(), "\n")
	if !strings.Contains(lines[bottom], "│ Mesaj") || !strings.Contains(lines[bottom-1], "│ Enter Mesaj yaz") {
		t.Fatalf("idle input is missing from the side column: %q", lines)
	}
	m.chatKey("enter")
	m.input = strings.Repeat("uzun metin ", 12) + "son"
	m.room.state.Chat = append(m.room.state.Chat, room.ChatMessage{ID: 1, Username: "Ada", Text: "Yeni mesaj"})
	lines = strings.Split(m.View(), "\n")
	if !strings.Contains(lines[bottom], "│ Mesaj") || !strings.Contains(lines[bottom], "son"+inputCursor()) ||
		!strings.Contains(lines[bottom-1], "│ Enter Gönder · Esc İptal") {
		t.Fatalf("composer moved or hid draft end: %q", lines)
	}
}
