// Package youtube retrieves metadata using yt-dlp.
package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// Runner executes yt-dlp with the supplied arguments.
type Runner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

// Client retrieves YouTube metadata.
type Client struct {
	runner Runner
}

// New creates a client using runner.
func New(runner Runner) *Client {
	return &Client{runner: runner}
}

// Result describes a video returned by a search.
type Result struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	URL       string  `json:"url"`
	Album     string  `json:"album,omitempty"`
	Artist    string  `json:"artist,omitempty"`
	Duration  float64 `json:"duration_sec,omitempty"`
	Thumbnail string  `json:"thumbnail_url,omitempty"`
}

type entry struct {
	Result
	Duration   float64 `json:"duration"`
	Uploader   string  `json:"uploader"`
	Channel    string  `json:"channel"`
	Thumbnails []struct {
		URL    string `json:"url"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	} `json:"thumbnails"`
}

// Search retrieves up to limit videos matching query.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Result, error) {
	query = strings.TrimSpace(query)
	if query == "" || limit < 1 {
		return nil, i18n.Err("youtube.search_invalid")
	}
	data, err := c.runner.Run(ctx, "--ignore-config", "-J", "--flat-playlist", "--", fmt.Sprintf("ytsearch%d:%s", limit, query))
	if err != nil {
		return nil, i18n.Errorf("youtube.search_failed", err)
	}

	var response struct {
		Entries []*entry `json:"entries"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, i18n.Errorf("youtube.search_parse", err)
	}

	results := make([]Result, 0, len(response.Entries))
	for _, item := range response.Entries {
		if item == nil || item.ID == "" {
			continue
		}
		result := item.result()
		results = append(results, result)
		if len(results) == limit {
			break
		}
	}
	return results, nil
}

func (item entry) result() Result {
	result := item.Result
	result.Duration = item.Duration
	if result.Artist == "" {
		result.Artist = item.Uploader
	}
	if result.Artist == "" {
		result.Artist = item.Channel
	}
	if result.URL == "" {
		result.URL = WatchURL(result.ID)
	}
	bestArea := -1
	for _, thumb := range item.Thumbnails {
		area := thumb.Width * thumb.Height
		if thumb.URL != "" && area >= bestArea {
			result.Thumbnail = thumb.URL
			bestArea = area
		}
	}
	return result
}
