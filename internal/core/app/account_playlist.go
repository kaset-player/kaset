package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// AccountPlaylistCatalog is the optional browser account section.
type AccountPlaylistCatalog struct {
	Enabled bool
	Lists   []youtube.AccountPlaylist
}

// AccountPlaylists reads or explicitly refreshes the account playlist metadata cache.
func (s *Service) AccountPlaylists(ctx context.Context, refresh bool) (AccountPlaylistCatalog, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return AccountPlaylistCatalog{}, err
	}
	settings, err := config.Load(paths.Config)
	if err != nil {
		return AccountPlaylistCatalog{}, err
	}
	browser := settings.YouTube.CookiesFromBrowser
	if browser == "" {
		return AccountPlaylistCatalog{}, nil
	}
	result := AccountPlaylistCatalog{Enabled: true}
	path := filepath.Join(filepath.Dir(paths.Thumbs), fmt.Sprintf("youtube-playlists-%x.json", sha256.Sum256([]byte(browser))))
	if !refresh {
		info, err := os.Stat(path)
		if err == nil && time.Since(info.ModTime()) <= 24*time.Hour && info.Size() <= 4<<20 {
			if data, err := os.ReadFile(path); err == nil {
				_ = json.Unmarshal(data, &result.Lists)
			}
		}
		return result, nil
	}
	result.Lists, err = s.youtube.AccountPlaylists(ctx, browser)
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if cacheErr := writeAccountPlaylistCache(path, result.Lists); cacheErr != nil && err == nil {
		return result, cacheErr
	}
	return result, err
}

func writeAccountPlaylistCache(path string, lists []youtube.AccountPlaylist) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".youtube-playlists-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	if err := errors.Join(json.NewEncoder(file).Encode(lists), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// AccountPlaylistTracks opens an account list using the configured local browser.
func (s *Service) AccountPlaylistTracks(ctx context.Context, id string) ([]youtube.Result, error) {
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	playlist, err := s.youtube.AccountPlaylistTracks(ctx, settings.YouTube.CookiesFromBrowser, id)
	return playlist.Entries, err
}
