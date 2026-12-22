package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// Lyrics reads a local .lrc or .txt sidecar for an audio file or downloaded video.
func (s *Service) Lyrics(ctx context.Context, target string) (string, error) {
	path := target
	if !regularFile(path) {
		id, err := youtube.VideoID(target)
		if err != nil {
			return "", i18n.Errorf("app.lyrics_target_not_found", target)
		}
		db, err := openLibrary(ctx)
		if err != nil {
			return "", err
		}
		defer func() { _ = db.Close() }()
		track, err := db.TrackByID(ctx, id)
		if err != nil || track.Path == "" {
			return "", i18n.Errorf("app.lyrics_local_not_found", id)
		}
		path = track.Path
	}
	base := strings.TrimSuffix(path, filepath.Ext(path))
	for _, suffix := range []string{".lrc", ".txt"} {
		sidecar := base + suffix
		if !regularFile(sidecar) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		file, err := os.Open(sidecar)
		if err != nil {
			return "", i18n.Errorf("app.lyrics_file", err)
		}
		const limit = 256 << 10
		data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
		_ = file.Close()
		if readErr != nil {
			return "", i18n.Errorf("app.lyrics_read", readErr)
		}
		if len(data) > limit {
			return "", i18n.Err("app.lyrics_too_large")
		}
		return string(data), nil
	}
	return "", i18n.Errorf("app.lyrics_not_found", base)
}
