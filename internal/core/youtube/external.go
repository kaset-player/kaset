package youtube

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

type externalProbe struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	WebpageURL string `json:"webpage_url"`
	URL        string `json:"url"`
	Formats    []struct {
		URL string `json:"url"`
	} `json:"formats"`
	Entries []json.RawMessage `json:"entries"`
}

// SimulateExternal verifies with yt-dlp (without cookies or config) that rawURL is playable
// and returns the final webpage URL after any redirects.
func (c *Client) SimulateExternal(ctx context.Context, rawURL string) (string, error) {
	data, err := c.runner.Run(ctx, "--ignore-config", "--no-playlist", "--simulate", "--skip-download", "-J", "--", rawURL)
	if err != nil {
		return "", i18n.Errorf("youtube.external_open", err)
	}
	var info externalProbe
	if err := json.Unmarshal(data, &info); err != nil {
		return "", i18n.Errorf("youtube.external_info", err)
	}
	if len(info.Entries) > 0 && info.URL == "" && len(info.Formats) == 0 {
		return "", i18n.Err("youtube.external_single")
	}
	finalURL := rawURL
	if info.WebpageURL != "" {
		if !isHTTPURL(info.WebpageURL) {
			return "", i18n.Err("youtube.external_redirect_scheme")
		}
		finalURL = info.WebpageURL
	}
	if info.URL != "" && !isHTTPURL(info.URL) {
		return "", i18n.Err("youtube.external_unsafe_scheme")
	}
	for _, f := range info.Formats {
		if f.URL != "" && !isHTTPURL(f.URL) {
			return "", i18n.Err("youtube.external_unsafe_scheme")
		}
	}
	if info.URL == "" && len(info.Formats) == 0 {
		return "", i18n.Err("youtube.external_no_media")
	}
	return finalURL, nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}
