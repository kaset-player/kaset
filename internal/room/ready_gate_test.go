package room

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientReadyGateHeaderAndValidation(t *testing.T) {
	var sawHeader bool
	var gotCmd Command
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawHeader = r.Header.Get(readyGateHeader) == "1"
		if r.Method == http.MethodPost {
			_ = json.NewDecoder(r.Body).Decode(&gotCmd)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"video":"aaaaaaaaaaa","track_sequence":4,"ready_gate":true,"gate":{"ready":1,"total":2,"expires_in":9.2},"revision":2}`))
	}))
	defer srv.Close()

	token := strings.Repeat("A", 43)
	invite := strings.Replace(srv.URL, "http://127.0.0.1", "http://localhost", 1) + Endpoint + "#" + token
	client, err := Join(invite)
	if err != nil {
		t.Fatal(err)
	}
	state, err := client.Ready(context.Background(), 4)
	if err != nil {
		t.Fatalf("Ready failed: %v", err)
	}
	if !sawHeader || gotCmd.Action != "ready" || gotCmd.Sequence != 4 {
		t.Fatalf("unexpected request: header=%t cmd=%+v", sawHeader, gotCmd)
	}
	if !state.ReadyGate || state.Gate == nil || state.Gate.Ready != 1 || state.Gate.Total != 2 {
		t.Fatalf("unexpected state: %+v", state)
	}

	// Reject corrupted gate payload (ready > total).
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"video":"aaaaaaaaaaa","ready_gate":true,"gate":{"ready":3,"total":2,"expires_in":5},"revision":1}`))
	}))
	defer badSrv.Close()
	badInvite := strings.Replace(badSrv.URL, "http://127.0.0.1", "http://localhost", 1) + Endpoint + "#" + token
	badClient, err := Join(badInvite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := badClient.State(context.Background()); err == nil {
		t.Fatal("client accepted invalid gate with ready > total")
	}
}
