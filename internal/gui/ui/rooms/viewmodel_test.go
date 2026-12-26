package rooms

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/update"
	"github.com/kaset-player/kaset/internal/core/youtube"
	"github.com/kaset-player/kaset/internal/gui/bridge"
	"github.com/kaset-player/kaset/internal/gui/ui/sidepanel"
)

func TestRoomsUnreadLast50ExternalApprovalAndSequentialDeviceSession(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "run"))
	_ = os.MkdirAll(filepath.Join(tmp, "run"), 0o700)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")

	// Seed a cached manifest so PeerWarning("0.0.1") is deterministic both offline and online
	// without making live GitHub network requests during unit tests.
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	warnMin := "0.2.0"
	now := time.Now().UTC()
	if err := update.SaveState(filepath.Join(filepath.Dir(paths.Log), "update_state.json"), update.CheckState{
		CheckedAt:  now,
		NotifiedAt: now,
		Manifest: &update.Manifest{
			Version:   "0.4.0",
			Severity:  "recommended",
			ExpiresAt: now.Add(24 * time.Hour),
			Compat:    update.Compat{WarnBelowPeer: &warnMin},
		},
	}); err != nil {
		t.Fatal(err)
	}

	extTrack, err := room.ExternalTrack("https://vimeo.com/123456789")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	serverState := room.State{
		Revision:       1,
		ServerVersion:  "0.0.1",
		Video:          extTrack.Video,
		Title:          "External Stream",
		Source:         extTrack.Source,
		ExternalMedia:  true,
		QueueSupported: true,
		ChatVersion:    2,
		Owner:          true,
		CanControl:     true,
		CanAppend:      true,
		Members: []room.Member{
			{ID: "m1", Username: "Ada", Owner: true},
			{ID: "m2", Username: "Bob", Owner: false},
		},
		Chat: []room.ChatMessage{
			{ID: 1, Username: "Ada", Text: "Initial history", SentAt: now},
		},
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(serverState)
	}))
	defer srv.Close()

	token := strings.Repeat("B", 43)
	invite := strings.Replace(srv.URL, "http://127.0.0.1", "http://localhost", 1) + room.Endpoint + "#" + token

	guiSvc := app.NewForFrontend(youtube.New(nil), app.FrontendGUI)
	guiSvc.SetPlayerStarter(func(_ context.Context, opts player.Options) (player.Player, error) {
		return player.NewFake(opts), nil
	})
	br := bridge.New(context.Background(), guiSvc, func(fn func()) { fn() })
	defer br.Close()
	ctrl := bridge.NewController(br)
	defer ctrl.StopAll()
	sideVM := sidepanel.NewViewModel(br, ctrl)

	var cbMu sync.Mutex
	var unreadBadge int
	var promptedURL string
	vm := NewViewModel(br, ctrl, sideVM,
		func(u int) {
			cbMu.Lock()
			unreadBadge = u
			cbMu.Unlock()
		},
		func(raw string) {
			cbMu.Lock()
			promptedURL = raw
			cbMu.Unlock()
		},
	)

	getCallbacks := func() (int, string) {
		cbMu.Lock()
		defer cbMu.Unlock()
		return unreadBadge, promptedURL
	}

	// User is on Search screen (chat not visible).
	vm.SetChatVisible(false, false)
	vm.JoinInvite(invite)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		_, gotURL := getCallbacks()
		if vm.State().Connected && gotURL != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st := vm.State()
	if !st.Connected {
		t.Fatalf("expected GUI room connection, status=%q", st.Status)
	}
	// Outdated server warning must appear in Events.
	wantWarn := guiSvc.PeerWarning("0.0.1")
	if wantWarn != "" {
		foundWarn := false
		for _, ev := range st.Events {
			if ev == wantWarn {
				foundWarn = true
				break
			}
		}
		if !foundWarn {
			t.Fatalf("expected outdated server warning %q in Events, got %v", wantWarn, st.Events)
		}
	}
	// Initial chat history must NOT count as unread (matches TUI).
	gotBadge, gotURL := getCallbacks()
	if st.UnreadChat != 0 || gotBadge != 0 {
		t.Fatalf("initial history must not count as unread: st=%d badge=%d", st.UnreadChat, gotBadge)
	}
	// Untrusted external URL must trigger prompt without opening silently.
	if gotURL != "https://vimeo.com/123456789" || guiSvc.IsTrustedExternalMedia(gotURL) {
		t.Fatalf("expected external approval prompt before trust, got %q", gotURL)
	}
	vm.ApproveExternalSource(gotURL)
	for time.Now().Before(deadline) {
		if guiSvc.IsTrustedExternalMedia(gotURL) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !guiSvc.IsTrustedExternalMedia(gotURL) {
		t.Fatal("expected ApproveExternalSource to persist trusted_media")
	}

	// Push 55 new messages -> capped at last 50, unread becomes 50 while off-screen, clears when Chat tab opens.
	mu.Lock()
	serverState.Revision = 2
	for id := uint64(2); id <= 56; id++ {
		serverState.Chat = append(serverState.Chat, room.ChatMessage{
			ID:       id,
			Username: "Bob",
			Text:     fmt.Sprintf("msg-%d", id),
			SentAt:   now,
		})
	}
	snapWith56 := serverState
	mu.Unlock()

	vm.applyRoomSnapshot(vm.sessionID, snapWith56)
	st = vm.State()
	if len(st.Chat) != 50 {
		t.Fatalf("expected chat history capped at 50, got %d", len(st.Chat))
	}
	gotBadge, _ = getCallbacks()
	if st.UnreadChat != 50 || gotBadge != 50 {
		t.Fatalf("expected 50 unread messages while chat hidden, got st=%d badge=%d", st.UnreadChat, gotBadge)
	}
	vm.SetChatVisible(true, true)
	gotBadge, _ = getCallbacks()
	if vm.State().UnreadChat != 0 || gotBadge != 0 {
		t.Fatalf("expected unread cleared when viewing Chat tab, got %d", vm.State().UnreadChat)
	}

	// Leave room from GUI -> releases room session lock so TUI can join from the same machine/device UUID immediately.
	vm.Leave()
	tuiSvc := app.New(youtube.New(nil))
	tuiSession, err := tuiSvc.OpenRoomSession(context.Background())
	if err != nil {
		t.Fatalf("TUI OpenRoomSession after GUI Leave failed: %v", err)
	}
	tuiSession.Close()
}

func TestRoomsSyncplayLocalTrackMatching(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(tmp, "run"))
	_ = os.MkdirAll(filepath.Join(tmp, "run"), 0o700)

	localAudio := filepath.Join(tmp, "song.flac")
	payload := []byte("fake-flac-bytes-for-syncplay-match")
	if err := os.WriteFile(localAudio, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	db, err := library.Open(context.Background(), paths.Library)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertLocalTrack(context.Background(), library.Track{
		ID:        "local:testtrack001",
		Title:     "Shared Anthem",
		Artist:    "Kaset Trio",
		Album:     "Demo",
		Duration:  180,
		Path:      localAudio,
		Source:    "local",
		FileSize:  int64(len(payload)),
		FileMtime: 1000,
	}); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	svc := app.NewForFrontend(youtube.New(nil), app.FrontendGUI)
	desc := &room.LocalDescriptor{
		Title:      "Shared Anthem",
		Artist:     "Kaset Trio",
		Album:      "Demo",
		DurationMS: 180000,
		Size:       int64(len(payload)),
	}
	rs := room.State{
		Revision:   1,
		Video:      "local:remotepeer1",
		Title:      "Shared Anthem",
		Artist:     "Kaset Trio",
		LocalMedia: true,
		Local:      desc,
	}

	rows := buildTrackRows(context.Background(), svc, rs)
	if len(rows) != 1 || !rows[0].ProbableMatch || rows[0].CandidateID != "local:testtrack001" {
		t.Fatalf("expected probable local match before approval, got %+v", rows)
	}
	if err := svc.ApproveRoomLocalMatch(context.Background(), desc, "local:testtrack001"); err != nil {
		t.Fatalf("ApproveRoomLocalMatch: %v", err)
	}
	rows = buildTrackRows(context.Background(), svc, rs)
	if len(rows) != 1 || !rows[0].LocalMatched {
		t.Fatalf("expected LocalMatched=true after approval, got %+v", rows)
	}
}
