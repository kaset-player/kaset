package library

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOfflinePlaylistTransactions(t *testing.T) {
	ctx := t.Context()
	store, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	a, b := Track{ID: "a", Title: "A"}, Track{ID: "b", Title: "B"}
	if err := store.Import(ctx, "imported", "source", true, []Track{a, a}); err != nil {
		t.Fatal(err)
	}
	report, err := store.Sync(ctx, "imported", []Track{b, b})
	if err != nil || report.Added != 1 || !reflect.DeepEqual(report.Missing, []string{"a"}) {
		t.Fatalf("Sync: %+v, %v", report, err)
	}
	pending, err := store.PendingOffline(ctx, "imported")
	if err != nil || !reflect.DeepEqual(pending, []string{"a", "b"}) {
		t.Fatalf("PendingOffline: %v, %v", pending, err)
	}
	if err := store.CreatePlaylist(ctx, "local"); err != nil {
		t.Fatal(err)
	}
	if err := store.AddTrack(ctx, "local", b); err != nil {
		t.Fatal(err)
	}
	if err := store.SetOffline(ctx, "local", true); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveTrack(ctx, "imported", "a"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetOffline(ctx, "imported", false); err != nil {
		t.Fatal(err)
	}
	var position int
	if err := store.db.QueryRowContext(ctx, "SELECT position FROM playlist_tracks pt JOIN playlists p ON p.id=pt.playlist_id WHERE p.name='imported' AND pt.track_id='b'").Scan(&position); err != nil || position != 0 {
		t.Fatalf("remaining position: %d, %v", position, err)
	}
	pending, err = store.PendingOffline(ctx, "local")
	if err != nil || !reflect.DeepEqual(pending, []string{"b"}) {
		t.Fatalf("shared download was not kept: %v, %v", pending, err)
	}
	b.Path = "/music/b.opus"
	if err := store.FinishDownload(ctx, b); err != nil {
		t.Fatal(err)
	}
	if done, err := store.CleanOrphan(ctx, Orphan{ID: b.ID, Path: b.Path}, func(string) error {
		t.Fatal("attempted to remove a referenced file")
		return nil
	}); err != nil || done {
		t.Fatalf("CleanOrphan: %t, %v", done, err)
	}
}

func TestMigrationReopensExistingLibrary(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "library.db")
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePlaylist(ctx, "existing"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	list, err := store.Playlists(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "existing" {
		t.Fatalf("Playlists: %+v, %v", list, err)
	}
	if _, err := store.PlaylistTracks(ctx, "absent"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing playlist: %v", err)
	}
}
