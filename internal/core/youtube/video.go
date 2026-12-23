package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

var videoID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")

// VideoID extracts an ID from a YouTube video link or a bare ID.
func VideoID(input string) (string, error) {
	if videoID.MatchString(input) {
		return input, nil
	}
	u, err := url.Parse(input)
	if err == nil && (u.Scheme == "https" || u.Scheme == "http") {
		var id string
		switch u.Hostname() {
		case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com":
			if u.Path == "/watch" {
				id = u.Query().Get("v")
			}
		case "youtu.be":
			id = strings.TrimPrefix(u.Path, "/")
		}
		if videoID.MatchString(id) {
			return id, nil
		}
	}
	return "", i18n.Err("youtube.video_invalid")
}

// WatchURL builds the canonical URL for a validated video ID.
func WatchURL(id string) string { return "https://www.youtube.com/watch?v=" + id }

// Metadata retrieves metadata for one video without downloading the media.
func (c *Client) Metadata(ctx context.Context, id string) (Result, error) {
	if c == nil || c.runner == nil {
		return Result{}, errors.New("youtube runner not configured")
	}
	data, err := c.runner.Run(ctx, "--ignore-config", "--no-playlist", "--skip-download", "-J", "--", WatchURL(id))
	if err != nil {
		return Result{}, i18n.Errorf("youtube.video_meta_failed", err)
	}
	var item entry
	if err := json.Unmarshal(data, &item); err != nil {
		return Result{}, i18n.Errorf("youtube.video_info", err)
	}
	if item.ID != id || item.Title == "" {
		return Result{}, i18n.Errorf("youtube.video_meta_missing", id)
	}
	return item.result(), nil
}
