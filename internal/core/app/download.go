package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/download"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// Download saves an audio track once and returns its final path.
func (s *Service) Download(ctx context.Context, input, format string) (string, error) {
	return s.DownloadProgress(ctx, input, format, nil)
}

// DownloadProgress saves one track and reports transfer progress.
func (s *Service) DownloadProgress(ctx context.Context, input, format string, progress func(string)) (path string, err error) {
	id, err := youtube.VideoID(input)
	if err != nil {
		return "", err
	}
	paths, err := config.ResolvePaths()
	if err != nil {
		return "", err
	}
	settings, err := config.Load(paths.Config)
	if err != nil {
		return "", err
	}
	s.downloadOnce.Do(func() { s.downloadSlots = make(chan struct{}, settings.MaxParallelDownloads) })
	select {
	case s.downloadSlots <- struct{}{}:
		defer func() { <-s.downloadSlots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if format == "" {
		format = settings.AudioFormat
	}
	if !config.AudioFormat(format) {
		return "", i18n.Err("app.audio_format_invalid")
	}
	if err := ensureAppData(ctx, paths, s.Frontend()); err != nil {
		return "", err
	}
	db, err := library.Open(ctx, paths.Library)
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	// Lock relative to the database so callers using different music paths still serialize.
	lock, err := download.Lock(ctx, filepath.Dir(paths.Library), id)
	if err != nil {
		return "", i18n.Errorf("app.download_lock", err)
	}
	defer func() { _ = lock.Close() }()

	t, err := db.TrackByID(ctx, id)
	if err != nil && !errors.Is(err, library.ErrNotFound) {
		return "", err
	}
	if t.Path != "" && regularFile(t.Path) {
		return t.Path, nil
	}
	if err := os.MkdirAll(settings.MusicDir, 0o700); err != nil {
		return "", i18n.Errorf("app.music_dir", err)
	}
	if existing, err := download.Existing(settings.MusicDir, id); err != nil {
		return "", err
	} else if existing != "" {
		if err := download.Verify(ctx, existing); err != nil {
			return "", i18n.Errorf("app.existing_audio_verify", existing, err)
		}
		if t.Title == "" {
			t.ID, t.Title = id, id
		}
		t.Path = existing
		return existing, db.FinishDownload(ctx, t)
	}

	if err := db.BeginDownload(ctx, id); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			update, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			err = errors.Join(err, db.FailDownload(update, id, err))
		}
	}()
	dir, err := os.MkdirTemp(settings.MusicDir, ".kaset-download-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var runner download.Runner = youtube.ExecRunner{}
	if progress != nil {
		runner = download.ProgressRunner{Progress: progress, RunTo: youtube.ExecRunner{}.RunTo}
	}
	file, err := fetchDownload(ctx, runner, dir, youtube.WatchURL(id), format, settings.YouTube.CookiesFromBrowser)
	if err != nil {
		return "", err
	}
	if file.ID != id {
		return "", i18n.Errorf("app.downloaded_id_mismatch", file.ID)
	}
	path = filepath.Join(settings.MusicDir, filepath.Base(file.Path))
	if err := os.Link(file.Path, path); err != nil {
		return "", i18n.Errorf("app.download_incomplete", err)
	}
	err = db.FinishDownload(ctx, library.Track{
		ID: id, Title: file.Title, Artist: file.Artist, Duration: file.Duration, Thumbnail: file.Thumbnail, Path: path,
	})
	return path, err
}

func fetchDownload(ctx context.Context, runner download.Runner, root, url, format, browser string) (download.File, error) {
	public, err := os.MkdirTemp(root, "public-")
	if err != nil {
		return download.File{}, err
	}
	file, err := download.Fetch(ctx, runner, public, url, format, "")
	if !errors.Is(err, download.ErrSignInRequired) || browser == "" || ctx.Err() != nil {
		return file, err
	}
	authenticated, mkdirErr := os.MkdirTemp(root, "browser-")
	if mkdirErr != nil {
		return download.File{}, errors.Join(err, mkdirErr)
	}
	file, retryErr := download.Fetch(ctx, runner, authenticated, url, format, browser)
	if retryErr != nil {
		return download.File{}, i18n.Errorf("app.download_browser_failed", retryErr)
	}
	return file, nil
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
