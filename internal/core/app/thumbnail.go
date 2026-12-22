package app

import (
	"context"
	"image"
	"net/http"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/thumb"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// ThumbnailAsset describes a cached thumbnail file path and its raw JPEG bytes.
type ThumbnailAsset = thumb.Asset

// Thumbnail loads a decoded preview image for a YouTube video.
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

// ThumbnailAsset loads the cached JPEG bytes and file path for a YouTube video without rendering.
func (s *Service) ThumbnailAsset(ctx context.Context, input string) (ThumbnailAsset, error) {
	id, err := youtube.VideoID(input)
	if err != nil {
		return ThumbnailAsset{}, err
	}
	dir, err := config.ThumbnailDir()
	if err != nil {
		return ThumbnailAsset{}, i18n.Errorf("app.thumb_cache_path", err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	return thumb.Fetch(ctx, client, dir, id)
}
