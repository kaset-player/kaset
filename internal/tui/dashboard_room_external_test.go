package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/app"
	"github.com/kaset-player/kaset/internal/library"
	"github.com/kaset-player/kaset/internal/room"
	"github.com/kaset-player/kaset/internal/youtube"
)

func TestRoomExternalApprovalPromptAndPersistence(t *testing.T) {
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
			status:    "Harici bağlantı bekliyor. Birlikte ekranında o ile incele ve aç.",
			state:     app.RoomState{Video: "web-1234", Source: source, Title: "Harici medya · vimeo.com", Revision: 1},
		},
	}

	if !strings.Contains(m.roomShortcutLine(), roomExternalApproveKey) {
		t.Fatalf("expected %q in room shortcut line: %q", roomExternalApproveKey, m.roomShortcutLine())
	}

	_ = m.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if m.promptAction == nil || !strings.Contains(m.prompt, source) || !strings.Contains(m.prompt, "IP") {
		t.Fatalf("expected prompt with full URL and IP warning, got: %q", m.prompt)
	}

	// Non-"aç" confirmation must not approve.
	cmd := m.promptAction("evet")
	if cmd != nil || len(m.room.approvals) != 0 {
		t.Fatal("non-aç input approved external media")
	}

	// Exact "aç" confirmation approves and persists trust.
	cmd = m.promptAction("aç")
	if cmd == nil {
		t.Fatal("expected persistence command on aç confirmation")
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
	if !strings.Contains(got, "Başlamak için bekleniyor · 2/3 hazır · 9 sn") {
		t.Fatalf("unexpected gate status line: %q", got)
	}

	m.room.status = "Harici bağlantı bekliyor. Birlikte ekranında o ile incele ve aç."
	got = m.statusLine()
	if !strings.Contains(got, "Harici bağlantı bekliyor") {
		t.Fatalf("expected external approval notice to take precedence, got: %q", got)
	}
}
