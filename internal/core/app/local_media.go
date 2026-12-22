package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// LocalScanSummary reports the result of scanning configured local music folders.
type LocalScanSummary struct {
	Folders int `json:"folders"`
	Added   int `json:"added"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
	Missing int `json:"missing"`
}

func (s *Service) localMediaRunner() localmedia.Runner {
	if s.localRunner != nil {
		return s.localRunner
	}
	return localmedia.DefaultRunner()
}

func expandHomeDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", i18n.Errorf("config.home_dir_not_found", err)
		}
		if dir == "~" {
			return home, nil
		}
		return filepath.Join(home, dir[2:]), nil
	}
	return dir, nil
}

// AddLocalFolder validates and stores a local music folder for scanning.
func (s *Service) AddLocalFolder(ctx context.Context, dir string) (string, error) {
	expanded, err := expandHomeDir(dir)
	if err != nil {
		return "", err
	}
	canonical, err := localmedia.CanonicalFolder(expanded)
	if err != nil {
		return "", err
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	if err := db.AddLocalFolder(ctx, canonical); err != nil {
		return "", err
	}
	return canonical, nil
}

// RemoveLocalFolder unregisters a local music folder without deleting any files on disk.
func (s *Service) RemoveLocalFolder(ctx context.Context, dir string) error {
	expanded, err := expandHomeDir(dir)
	if err != nil {
		return err
	}
	target := filepath.Clean(expanded)
	if canonical, err := localmedia.CanonicalFolder(expanded); err == nil {
		target = canonical
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return db.RemoveLocalFolder(ctx, target)
}

// LocalFolders returns all configured local music folders.
func (s *Service) LocalFolders(ctx context.Context) ([]string, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return db.LocalFolders(ctx)
}

// ScanLocalFolders scans all configured local music folders incrementally.
func (s *Service) ScanLocalFolders(ctx context.Context) (LocalScanSummary, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return LocalScanSummary{}, err
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return LocalScanSummary{}, err
	}
	defer func() { _ = db.Close() }()

	folders, err := db.LocalFolders(ctx)
	if err != nil {
		return LocalScanSummary{}, err
	}
	prevTracks, err := db.LocalTracks(ctx, true)
	if err != nil {
		return LocalScanSummary{}, err
	}
	existing := make(map[string]localmedia.ExistingFile, len(prevTracks))
	for _, t := range prevTracks {
		if t.Path != "" {
			existing[t.Path] = localmedia.ExistingFile{
				ID:      t.ID,
				Size:    t.FileSize,
				ModTime: t.FileMtime,
			}
		}
	}

	summary := LocalScanSummary{Folders: len(folders)}
	allSeen := make(map[string]bool)
	runner := s.localMediaRunner()

	for _, folder := range folders {
		res, scanErr := localmedia.ScanFolder(ctx, runner, folder, existing, paths.Thumbs)
		if scanErr != nil {
			if ctx.Err() != nil {
				return summary, ctx.Err()
			}
			// Folder temporarily unavailable; skip without aborting other folders.
			continue
		}
		for p := range res.SeenPaths {
			allSeen[p] = true
		}
		summary.Added += res.Added
		summary.Updated += res.Updated
		summary.Skipped += res.Skipped
		summary.Failed += res.Failed
		for _, tr := range res.Tracks {
			if err := db.UpsertLocalTrack(ctx, library.Track{
				ID:        tr.ID,
				Title:     tr.Title,
				Artist:    tr.Artist,
				Album:     tr.Album,
				Duration:  tr.DurationSec,
				ThumbPath: tr.ThumbPath,
				Path:      tr.Path,
				Source:    "local",
				FileSize:  tr.Size,
				FileMtime: tr.ModTime,
			}); err != nil {
				return summary, err
			}
		}
	}

	missing, err := db.MarkMissingLocalTracks(ctx, allSeen)
	if err != nil {
		return summary, err
	}
	summary.Missing = missing
	return summary, nil
}

// SearchLocal searches indexed local audio tracks by title, artist, or album.
func (s *Service) SearchLocal(ctx context.Context, query string) ([]youtube.Result, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.SearchLocalTracks(ctx, query)
	if err != nil {
		return nil, err
	}
	return resultsFromTracks(tracks), nil
}
