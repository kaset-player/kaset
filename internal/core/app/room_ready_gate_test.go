package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/room"
)

func TestReadyGateHelpersAndOldServerCompat(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	// Old server (ReadyGate=false) never sends ready.
	oldState := RoomState{Video: "aaaaaaaaaaa", TrackSequence: 2, ReadyGate: false}
	if shouldSendReady(oldState, 0) {
		t.Fatal("shouldSendReady should be false for old servers")
	}

	// New server sends once per TrackSequence.
	newState := RoomState{Video: "aaaaaaaaaaa", TrackSequence: 2, ReadyGate: true, Gate: &room.Gate{Ready: 2, Total: 3, ExpiresIn: 8.1}}
	if !shouldSendReady(newState, 0) || !shouldSendReady(newState, 1) || shouldSendReady(newState, 2) {
		t.Fatal("unexpected shouldSendReady behavior")
	}
	if !playbackWaiting(newState) {
		t.Fatal("playbackWaiting should be true while Gate is active")
	}
	if got := gateStatusText(newState.Gate); got != "Waiting to start · 2/3 ready · 9 s" {
		t.Fatalf("unexpected gateStatusText: %q", got)
	}

	// sendImmediateReady sends once and skips on old server.
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var cmd room.Command
		_ = json.NewDecoder(r.Body).Decode(&cmd)
		if cmd.Action == "ready" && cmd.Sequence == 2 {
			calls++
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"video":"aaaaaaaaaaa","track_sequence":2,"ready_gate":true,"revision":2}`))
	}))
	defer srv.Close()
	token := strings.Repeat("A", 43)
	invite := strings.Replace(srv.URL, "http://127.0.0.1", "http://localhost", 1) + room.Endpoint + "#" + token
	client, err := room.Join(invite)
	if err != nil {
		t.Fatal(err)
	}
	var sentSeq uint64
	sendImmediateReady(context.Background(), client, oldState, &sentSeq)
	if calls != 0 || sentSeq != 0 {
		t.Fatalf("sent ready to old server: calls=%d sentSeq=%d", calls, sentSeq)
	}
	sendImmediateReady(context.Background(), client, newState, &sentSeq)
	sendImmediateReady(context.Background(), client, newState, &sentSeq)
	if calls != 1 || sentSeq != 2 {
		t.Fatalf("expected exactly 1 ready call, got calls=%d sentSeq=%d", calls, sentSeq)
	}
}
