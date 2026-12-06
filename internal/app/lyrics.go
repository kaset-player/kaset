package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/kaset-player/kaset/internal/youtube"
)

// Lyrics reads a local .lrc or .txt sidecar for an audio file or downloaded video.
func (s *Service) Lyrics(ctx context.Context, target string) (string, error) {
	path := target
	if !regularFile(path) {
		id, err := youtube.VideoID(target)
		if err != nil {
			return "", fmt.Errorf("ses dosyası veya indirilmiş video bulunamadı: %q", target)
		}
		db, err := openLibrary(ctx)
		if err != nil {
			return "", err
		}
		defer func() { _ = db.Close() }()
		track, err := db.TrackByID(ctx, id)
		if err != nil || track.Path == "" {
			return "", fmt.Errorf("video için yerel ses dosyası bulunamadı: %s", id)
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
			return "", fmt.Errorf("şarkı sözü dosyası: %w", err)
		}
		const limit = 256 << 10
		data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
		_ = file.Close()
		if readErr != nil {
			return "", fmt.Errorf("şarkı sözleri okunamadı: %w", readErr)
		}
		if len(data) > limit {
			return "", fmt.Errorf("şarkı sözü dosyası 256 KiB sınırını aşıyor")
		}
		return string(data), nil
	}
	return "", fmt.Errorf("şarkı sözü dosyası bulunamadı: %q", base)
}
