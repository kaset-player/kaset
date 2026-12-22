package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/download"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// Clean lists orphaned downloads and removes them only with explicit confirmation.
func (s *Service) Clean(ctx context.Context, confirmed bool) ([]library.Orphan, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return nil, err
	}
	if err := ensureAppData(ctx, paths, s.Frontend()); err != nil {
		return nil, err
	}
	db, err := library.Open(ctx, paths.Library)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	orphans, err := db.Orphans(ctx)
	if err != nil || !confirmed || len(orphans) == 0 {
		return orphans, err
	}
	settings, err := config.Load(paths.Config)
	if err != nil {
		return nil, err
	}
	removed := []library.Orphan{}
	for _, item := range orphans {
		ok, err := cleanOne(ctx, db, paths.Library, settings.MusicDir, item)
		if err != nil {
			return removed, i18n.Errorf("app.clean_failed", item.Path, err)
		}
		if ok {
			removed = append(removed, item)
		}
	}
	return removed, nil
}

func cleanOne(ctx context.Context, db *library.Store, dbPath, musicDir string, item library.Orphan) (bool, error) {
	id, err := youtube.VideoID(item.ID)
	if err != nil || id != item.ID {
		return false, i18n.Err("app.clean_invalid_id")
	}
	lock, err := download.Lock(ctx, filepath.Dir(dbPath), id)
	if err != nil {
		return false, err
	}
	defer func() { _ = lock.Close() }()
	return db.CleanOrphan(ctx, item, func(path string) error {
		if filepath.Dir(filepath.Clean(path)) != musicDir {
			return i18n.Err("app.clean_outside_music_dir")
		}
		dir, err := os.OpenRoot(musicDir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer func() { _ = dir.Close() }()
		name := filepath.Base(path)
		info, err := dir.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return i18n.Err("app.clean_not_regular")
		}
		return dir.Remove(name)
	})
}
