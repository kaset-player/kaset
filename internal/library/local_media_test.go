package library

import (
	"context"
	"errors"
	"testing"
)

func TestLocalFoldersAndTracksLifecycle(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.AddLocalFolder(ctx, "/music/rock"); err != nil {
		t.Fatalf("AddLocalFolder: %v", err)
	}
	if err := store.AddLocalFolder(ctx, "/music/rock"); err != nil {
		t.Fatalf("AddLocalFolder idempotent: %v", err)
	}
	folders, err := store.LocalFolders(ctx)
	if err != nil || len(folders) != 1 || folders[0] != "/music/rock" {
		t.Fatalf("LocalFolders: %v %v", folders, err)
	}

	track := Track{
		ID:        "local-0123456789abcdef",
		Title:     "Anatolian Groove",
		Artist:    "Barış",
		Album:     "Retro",
		Duration:  215.5,
		ThumbPath: "/music/rock/cover.jpg",
		Path:      "/music/rock/groove.flac",
		FileSize:  12345,
		FileMtime: 1700000000,
	}
	if err := store.UpsertLocalTrack(ctx, track); err != nil {
		t.Fatalf("UpsertLocalTrack: %v", err)
	}
	if err := store.UpdateTrackSHA256(ctx, track.ID, "deadbeef"); err != nil {
		t.Fatalf("UpdateTrackSHA256: %v", err)
	}

	got, err := store.TrackByID(ctx, track.ID)
	if err != nil {
		t.Fatalf("TrackByID: %v", err)
	}
	if got.Source != "local" || got.Album != "Retro" || got.SHA256 != "deadbeef" || got.Missing {
		t.Fatalf("unexpected TrackByID: %+v", got)
	}

	// Updating mtime must invalidate cached SHA256.
	track.FileMtime++
	if err := store.UpsertLocalTrack(ctx, track); err != nil {
		t.Fatalf("UpsertLocalTrack mtime update: %v", err)
	}
	got, _ = store.TrackByID(ctx, track.ID)
	if got.SHA256 != "" {
		t.Fatalf("expected sha256 cleared on mtime change, got %q", got.SHA256)
	}

	// SearchLocalTracks matches title, artist, and album.
	found, err := store.SearchLocalTracks(ctx, "retro")
	if err != nil || len(found) != 1 {
		t.Fatalf("SearchLocalTracks: %v %v", found, err)
	}

	// Orphans and CleanOrphan must NEVER touch local tracks!
	orphans, err := store.Orphans(ctx)
	if err != nil || len(orphans) != 0 {
		t.Fatalf("local track must not appear in Orphans: %v %v", orphans, err)
	}
	deleted := false
	cleaned, err := store.CleanOrphan(ctx, Orphan{ID: track.ID, Path: track.Path}, func(string) error {
		deleted = true
		return nil
	})
	if err != nil || cleaned || deleted {
		t.Fatalf("CleanOrphan must never delete local track: cleaned=%v deleted=%v err=%v", cleaned, deleted, err)
	}

	// Missing tracking preserves DB row without deleting it.
	missingCount, err := store.MarkMissingLocalTracks(ctx, map[string]bool{})
	if err != nil || missingCount != 1 {
		t.Fatalf("MarkMissingLocalTracks: count=%d err=%v", missingCount, err)
	}
	visible, err := store.LocalTracks(ctx, false)
	if err != nil || len(visible) != 0 {
		t.Fatalf("expected 0 visible local tracks when missing, got %v %v", visible, err)
	}
	all, err := store.LocalTracks(ctx, true)
	if err != nil || len(all) != 1 || !all[0].Missing {
		t.Fatalf("expected 1 missing local track in includeMissing, got %+v %v", all, err)
	}

	// Approval storage.
	if err := store.SaveLocalMatchApproval(ctx, "remote-key-1", track.ID); err != nil {
		t.Fatalf("SaveLocalMatchApproval: %v", err)
	}
	approvedID, err := store.LocalMatchApproval(ctx, "remote-key-1")
	if err != nil || approvedID != track.ID {
		t.Fatalf("LocalMatchApproval: %q %v", approvedID, err)
	}

	if err := store.RemoveLocalFolder(ctx, "/music/rock"); err != nil {
		t.Fatalf("RemoveLocalFolder: %v", err)
	}
	if err := store.RemoveLocalFolder(ctx, "/music/rock"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second remove, got %v", err)
	}
}
