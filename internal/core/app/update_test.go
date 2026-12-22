package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/update"
)

func TestPeerBlockRequiresCriticalAndWarnsBeforeDisconnect(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	statePath, err := updateStatePath()
	if err != nil {
		t.Fatal(err)
	}
	threshold := "0.2.1"
	svc := New(nil)

	// Non-critical manifest with BlockBelowPeer must NOT block.
	if err := update.SaveState(statePath, update.CheckState{
		Manifest: &update.Manifest{
			Schema: 1, Version: "0.2.2", Severity: "recommended",
			PublishedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(time.Hour),
			Compat: update.Compat{BlockBelowPeer: &threshold},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if reason := svc.PeerBlock("0.2.0"); reason != "" {
		t.Fatalf("non-critical manifest must not block: %q", reason)
	}

	// Critical manifest with BlockBelowPeer blocks old server on join after grace warning.
	if err := update.SaveState(statePath, update.CheckState{
		Manifest: &update.Manifest{
			Schema: 1, Version: "0.2.2", Severity: "critical",
			PublishedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(time.Hour),
			Compat: update.Compat{BlockBelowPeer: &threshold},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if reason := svc.PeerBlock("0.2.0"); reason == "" {
		t.Fatal("expected critical PeerBlock reason for 0.2.0 < 0.2.1")
	}
	if reason := svc.PeerBlock("0.2.1"); reason != "" {
		t.Fatalf("unexpected block for 0.2.1: %q", reason)
	}

	// Verify followRoom displays warning and returns ErrPeerBlocked.
	oldGrace := peerBlockGrace
	peerBlockGrace = 10 * time.Millisecond
	defer func() { peerBlockGrace = oldGrace }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"video":"aaaaaaaaaaa","server_version":"0.2.0","revision":1}`))
	}))
	defer srv.Close()
	token := strings.Repeat("A", 43)
	invite := strings.Replace(srv.URL, "http://127.0.0.1", "http://localhost", 1) + room.Endpoint + "#" + token
	client, err := room.Join(invite)
	if err != nil {
		t.Fatal(err)
	}
	var gotStatus string
	err = svc.followRoom(context.Background(), client, func(s string) { gotStatus = s }, nil, nil, nil, nil)
	if !errors.Is(err, ErrPeerBlocked) || !strings.Contains(gotStatus, "0.2.0") {
		t.Fatalf("expected ErrPeerBlocked with warning status, got err=%v status=%q", err, gotStatus)
	}
}

func TestApplyUpdateRejectsNonKasetFrontendAndMediaConfigPerFrontend(t *testing.T) {
	guiSvc := NewForFrontend(nil, FrontendGUI)
	if err := guiSvc.ApplyUpdate(context.Background(), io.Discard); err == nil {
		t.Fatal("expected ApplyUpdate to refuse non-kaset frontend")
	}
	tuiCfg := MediaConfigFor(FrontendTUI)
	guiCfg := MediaConfigFor(FrontendGUI)
	if tuiCfg.BusName != "org.mpris.MediaPlayer2.kaset" || tuiCfg.Identity != "kaset" {
		t.Fatalf("unexpected TUI MPRIS config: %+v", tuiCfg)
	}
	if guiCfg.BusName != "org.mpris.MediaPlayer2.kaset-gui" || guiCfg.Identity == tuiCfg.Identity {
		t.Fatalf("unexpected GUI MPRIS config: %+v", guiCfg)
	}
}
