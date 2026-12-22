package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func testRoomInvite(base string) string {
	token := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	return base + room.Endpoint + "#" + token
}

func setupLocalTrackEnv(t *testing.T, shareHash bool) (*Service, string, string) {
	t.Helper()
	tmp := t.TempDir()
	cfgDir := filepath.Join(tmp, "config", "kaset")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if !shareHash {
		if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[local_media]\nshare_hash = false\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))

	musicDir := filepath.Join(tmp, "secret-home-music")
	if err := os.MkdirAll(musicDir, 0o700); err != nil {
		t.Fatal(err)
	}
	songPath := filepath.Join(musicDir, "private-track.flac")
	if err := os.WriteFile(songPath, []byte("syncplay-local-audio-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := New(nil)
	svc.localRunner = fakeLocalRunner{jsonOut: []byte(`{
		"streams": [{"codec_type": "audio"}],
		"format": {"duration": "200.0", "tags": {"title": "Oda Yerel Şarkı", "artist": "Sanatçı", "album": "Albüm"}}
	}`)}

	ctx := context.Background()
	if _, err := svc.AddLocalFolder(ctx, musicDir); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ScanLocalFolders(ctx); err != nil {
		t.Fatal(err)
	}
	tracks, err := svc.LibraryResults(ctx)
	if err != nil || len(tracks) != 1 {
		t.Fatalf("expected 1 local track, got %v %v", tracks, err)
	}
	return svc, tracks[0].ID, songPath
}

func TestQueueLocalRoomTrackOldAndNewServerAndNoPathLeak(t *testing.T) {
	svc, localID, songPath := setupLocalTrackEnv(t, true)
	ctx := context.Background()

	// 1. Old server (LocalMedia: false) must reject local track without sending POST.
	postCount := 0
	oldSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			postCount++
		}
		_ = json.NewEncoder(w).Encode(room.State{Revision: 1, LocalMedia: false})
	}))
	defer oldSrv.Close()

	err := svc.QueueRoomTracks(ctx, testRoomInvite(oldSrv.URL), []youtube.Result{{ID: localID, Title: "Oda Yerel Şarkı"}}, nil)
	if !errors.Is(err, ErrRoomLocalMediaUnsupported) {
		t.Fatalf("expected ErrRoomLocalMediaUnsupported, got %v", err)
	}
	if postCount != 0 {
		t.Fatalf("must not POST local track to old server, got %d POSTs", postCount)
	}

	// 2. New server (LocalMedia: true) receives path-free descriptor with SHA-256.
	var capturedBody string
	var capturedCmd room.Command
	newSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Kaset-Local-Media") != "1" {
			t.Errorf("missing X-Kaset-Local-Media header")
		}
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			capturedBody = string(raw)
			_ = json.Unmarshal(raw, &capturedCmd)
		}
		_ = json.NewEncoder(w).Encode(room.State{Revision: 2, LocalMedia: true})
	}))
	defer newSrv.Close()

	if err := svc.QueueRoomTracks(ctx, testRoomInvite(newSrv.URL), []youtube.Result{{ID: localID, Title: "Oda Yerel Şarkı"}}, nil); err != nil {
		t.Fatalf("QueueRoomTracks new server: %v", err)
	}
	if strings.Contains(capturedBody, songPath) || strings.Contains(capturedBody, "secret-home-music") || strings.Contains(capturedBody, "private-track.flac") {
		t.Fatalf("file path leaked into room payload: %s", capturedBody)
	}
	if len(capturedCmd.Tracks) != 1 || capturedCmd.Tracks[0].Local == nil || len(capturedCmd.Tracks[0].Local.SHA256) != 64 {
		t.Fatalf("expected LocalDescriptor with sha256, got %+v", capturedCmd.Tracks)
	}
}

func TestShareHashFalseOmitsSHA256(t *testing.T) {
	svc, localID, _ := setupLocalTrackEnv(t, false)
	track, err := svc.buildRoomLocalTrack(context.Background(), localID)
	if err != nil {
		t.Fatalf("buildRoomLocalTrack: %v", err)
	}
	if track.Local == nil || track.Local.SHA256 != "" {
		t.Fatalf("expected empty SHA256 when share_hash=false, got %+v", track.Local)
	}
}

func TestResolveRoomLocalTrackExactProbableApprovalAndMissingReadyGate(t *testing.T) {
	svc, localID, songPath := setupLocalTrackEnv(t, true)
	ctx := context.Background()

	sum, err := localmedia.ComputeSHA256(ctx, songPath)
	if err != nil {
		t.Fatal(err)
	}

	// Exact SHA-256 match (lazily hashes local candidate and approves automatically).
	exact, err := svc.ResolveRoomLocalTrack(ctx, &room.LocalDescriptor{
		Kind: "local", Title: "Different Title", SHA256: sum,
	})
	if err != nil || exact.Kind != localmedia.MatchExact || !exact.Approved || exact.TrackID != localID {
		t.Fatalf("expected approved exact match, got %+v err=%v", exact, err)
	}

	// Probable match without SHA-256 requires one-time approval, then persists.
	probDesc := &room.LocalDescriptor{
		Kind: "local", Title: "oda yerel şarkı", Artist: "sanatçı", DurationMS: 200200,
	}
	prob, err := svc.ResolveRoomLocalTrack(ctx, probDesc)
	if err != nil || prob.Kind != localmedia.MatchProbable || prob.Approved {
		t.Fatalf("expected unapproved probable match, got %+v err=%v", prob, err)
	}
	if err := svc.ApproveRoomLocalMatch(ctx, probDesc, prob.TrackID); err != nil {
		t.Fatalf("ApproveRoomLocalMatch: %v", err)
	}
	probAfter, err := svc.ResolveRoomLocalTrack(ctx, probDesc)
	if err != nil || !probAfter.Approved || probAfter.TrackID != localID {
		t.Fatalf("expected persisted approval, got %+v err=%v", probAfter, err)
	}

	// Missing local file does NOT block ready-gate: client immediately sends action=ready.
	readySent := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var cmd room.Command
			_ = json.NewDecoder(r.Body).Decode(&cmd)
			if cmd.Action == "ready" && cmd.Sequence == 7 {
				readySent = true
			}
		}
		_ = json.NewEncoder(w).Encode(room.State{Revision: 3, LocalMedia: true, ReadyGate: true})
	}))
	defer srv.Close()

	client, err := room.Join(testRoomInvite(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	var rp roomPlayback
	var lastStatus string
	missingState := RoomState{
		Video:         "local-9999999999999999",
		Title:         "Bende Olmayan Şarkı",
		Local:         &room.LocalDescriptor{Kind: "local", Title: "Bende Olmayan Şarkı", DurationMS: 180000},
		TrackSequence: 7,
		ReadyGate:     true,
		Gate:          &room.Gate{Ready: 1, Total: 2, ExpiresIn: 10},
		Revision:      3,
	}
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	if err := rp.sync(ctx, svc, client, &roomAudioCache{}, missingState, 70, false, func(s string) { lastStatus = s }); err != nil {
		t.Fatalf("rp.sync missing local track: %v", err)
	}
	if !rp.localMissing || !readySent || !strings.Contains(lastStatus, "File missing") {
		t.Fatalf("expected localMissing=true, readySent=true, 'File missing' status; got localMissing=%v readySent=%v status=%q",
			rp.localMissing, readySent, lastStatus)
	}
}
