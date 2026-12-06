package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kaset-player/kaset/internal/config"
	"github.com/kaset-player/kaset/internal/download"
	"github.com/kaset-player/kaset/internal/library"
	"github.com/kaset-player/kaset/internal/youtube"
)

// Clean lists orphaned downloads and removes them only with explicit confirmation.
func (s *Service) Clean(ctx context.Context, confirmed bool) ([]library.Orphan, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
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
			return removed, fmt.Errorf("dosya temizlenemedi %q: %w", item.Path, err)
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
		return false, fmt.Errorf("geçersiz kütüphane kimliği")
	}
	lock, err := download.Lock(ctx, filepath.Dir(dbPath), id)
	if err != nil {
		return false, err
	}
	defer func() { _ = lock.Close() }()
	return db.CleanOrphan(ctx, item, func(path string) error {
		if filepath.Dir(filepath.Clean(path)) != musicDir {
			return fmt.Errorf("dosya yapılandırılan müzik dizininde değil")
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
			return fmt.Errorf("normal bir ses dosyası değil")
		}
		return dir.Remove(name)
	})
}
