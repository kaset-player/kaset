package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func TestRoomExternalApprovalPromptAndPersistence(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	svc := app.New(youtube.New(nil))
	source := "https://vimeo.com/987654321"
	m := &dashboard{
		ctx: t.Context(),
		svc: svc,
		tab: roomTab,
		room: listeningRoom{
			id:        1,
			cancel:    func() {},
			approvals: make(chan string, 1),
			status:    i18n.T("app.room_external_waiting"),
			state:     app.RoomState{Video: "web-1234", Source: source, Title: "External media · vimeo.com", Revision: 1},
		},
	}

	approveKey := i18n.T("tui.room_external_approve_key")
	if !strings.Contains(m.roomShortcutLine(), approveKey) {
		t.Fatalf("expected %q in room shortcut line: %q", approveKey, m.roomShortcutLine())
	}

	_ = m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if m.promptAction == nil || !strings.Contains(m.prompt, source) || !strings.Contains(m.prompt, "IP") {
		t.Fatalf("expected prompt with full URL and IP warning, got: %q", m.prompt)
	}

	// Non-"y" confirmation must not approve.
	cmd := m.promptAction("yes")
	if cmd != nil || len(m.room.approvals) != 0 {
		t.Fatal("non-y input approved external media")
	}

	// Exact "y" confirmation approves and persists trust.
	cmd = m.promptAction("y")
	if cmd == nil {
		t.Fatal("expected persistence command on y confirmation")
	}
	select {
	case got := <-m.room.approvals:
		if got != source {
			t.Fatalf("unexpected approved source: %q", got)
		}
	default:
		t.Fatal("expected source on approvals channel")
	}
	msg := cmd()
	if trustMsg, ok := msg.(roomExternalTrustResult); !ok || trustMsg.err != nil {
		t.Fatalf("unexpected trust result: %#v", msg)
	}
	if !svc.IsTrustedExternalMedia(source) {
		t.Fatal("expected external source to be remembered locally")
	}
}

func TestPlaylistTabOKeyDoesNotConflictWithRoomExternalKey(t *testing.T) {
	m := &dashboard{
		ctx:       t.Context(),
		svc:       app.New(youtube.New(nil)),
		tab:       playlistTab,
		playlists: []library.Playlist{{Name: "Favoriler"}},
		room: listeningRoom{
			id:        1,
			cancel:    func() {},
			approvals: make(chan string, 1),
			state:     app.RoomState{Video: "web-1234", Source: "https://vimeo.com/1", Revision: 1},
		},
	}

	cmd := m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if cmd == nil || m.promptAction != nil {
		t.Fatalf("expected playlistTab o key to trigger offline preparation, cmd=%v prompt=%v", cmd, m.prompt)
	}
}

func TestRoomUpdateSkipsDetailsForExternalMedia(t *testing.T) {
	m := &dashboard{
		ctx: t.Context(),
		svc: app.New(youtube.New(nil)),
		room: listeningRoom{
			id:     1,
			ctx:    t.Context(),
			cancel: func() {},
		},
	}

	_, cmd := m.Update(roomUpdate{
		id:    1,
		state: app.RoomState{Video: "web-1234", Source: "https://vimeo.com/1", Revision: 1},
	})
	if cmd != nil {
		t.Fatal("expected no loadMediaDetails command for external media")
	}

	_, cmd = m.Update(roomUpdate{
		id:    1,
		state: app.RoomState{Video: "-JdkeI1xDJk", Revision: 2},
	})
	if cmd == nil {
		t.Fatal("expected loadMediaDetails command for YouTube track")
	}
}

func TestRoomGateWaitingStatusLine(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	m := &dashboard{
		ctx: t.Context(),
		svc: app.New(youtube.New(nil)),
		tab: roomTab,
		room: listeningRoom{
			id:     1,
			cancel: func() {},
			state: app.RoomState{
				Video:    "aaaaaaaaaaa",
				Gate:     &room.Gate{Ready: 2, Total: 3, ExpiresIn: 8.4},
				Revision: 1,
			},
		},
	}
	got := m.statusLine()
	if !strings.Contains(got, "Waiting to start · 2/3 ready · 9 s") {
		t.Fatalf("unexpected gate status line: %q", got)
	}

	m.room.status = i18n.T("app.room_external_waiting")
	got = m.statusLine()
	if !strings.Contains(got, "External link pending") {
		t.Fatalf("expected external approval notice to take precedence, got: %q", got)
	}
}

func TestRoomPolicyPromptUsesOneAndTwo(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	m := &dashboard{tab: roomTab}
	var gotEveryone *bool
	m.askRoomPolicy(i18n.T("tui.room_policy_prompt"), func(everyone bool) tea.Cmd {
		gotEveryone = &everyone
		return nil
	})
	// Legacy Turkish letters must be rejected.
	_ = m.promptAction("h")
	if gotEveryone != nil || m.room.status != i18n.T("tui.room_bad_policy") {
		t.Fatalf("expected legacy 'h' to be rejected, gotEveryone=%v status=%q", gotEveryone, m.room.status)
	}
	// "1" selects host (everyone=false).
	_ = m.promptAction("1")
	if gotEveryone == nil || *gotEveryone {
		t.Fatalf("expected '1' to select host (everyone=false), got %v", gotEveryone)
	}
	// "2" selects everyone (everyone=true).
	gotEveryone = nil
	m.askRoomPolicy(i18n.T("tui.room_policy_prompt"), func(everyone bool) tea.Cmd {
		gotEveryone = &everyone
		return nil
	})
	_ = m.promptAction("2")
	if gotEveryone == nil || !*gotEveryone {
		t.Fatalf("expected '2' to select everyone (everyone=true), got %v", gotEveryone)
	}
}
