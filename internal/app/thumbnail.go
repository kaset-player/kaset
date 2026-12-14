package app

import (
	"context"
	"image"
	"net/http"
	"time"

	"github.com/kaset-player/kaset/internal/config"
	"github.com/kaset-player/kaset/internal/i18n"
	"github.com/kaset-player/kaset/internal/thumb"
	"github.com/kaset-player/kaset/internal/youtube"
)

// Thumbnail loads a preview image for a YouTube video.
func (s *Service) Thumbnail(ctx context.Context, input string) (image.Image, error) {
	id, err := youtube.VideoID(input)
	if err != nil {
		return nil, err
	}
	dir, err := config.ThumbnailDir()
	if err != nil {
		return nil, i18n.Errorf("app.thumb_cache_path", err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	return thumb.Load(ctx, client, dir, id)
}

// RenderThumbnail renders a square preview for the requested terminal mode.
func RenderThumbnail(source image.Image, mode string, cols, rows, cellWidth, cellHeight int) (string, error) {
	switch mode {
	case "symbols":
		return thumb.Symbols(thumb.Square(source, cols, 2*rows)), nil
	case "kitty":
		return thumb.Kitty(thumb.Square(source, cols*cellWidth, rows*cellHeight), cols, rows)
	case "sixel":
		return thumb.Sixel(thumb.Square(source, cols*cellWidth, rows*cellHeight)), nil
	default:
		return "", nil
	}
}
