package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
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
		return "", fmt.Errorf("harici medya açılamadı: %w", err)
	}
	var info externalProbe
	if err := json.Unmarshal(data, &info); err != nil {
		return "", fmt.Errorf("harici medya bilgisi okunamadı: %w", err)
	}
	if len(info.Entries) > 0 && info.URL == "" && len(info.Formats) == 0 {
		return "", fmt.Errorf("harici bağlantıda tek bir medya adresi belirt")
	}
	finalURL := rawURL
	if info.WebpageURL != "" {
		if !isHTTPURL(info.WebpageURL) {
			return "", fmt.Errorf("harici medya HTTP veya HTTPS dışında bir adrese yönlendi")
		}
		finalURL = info.WebpageURL
	}
	if info.URL != "" && !isHTTPURL(info.URL) {
		return "", fmt.Errorf("harici medya güvenli olmayan bir akış şeması döndürdü")
	}
	for _, f := range info.Formats {
		if f.URL != "" && !isHTTPURL(f.URL) {
			return "", fmt.Errorf("harici medya güvenli olmayan bir akış şeması döndürdü")
		}
	}
	if info.URL == "" && len(info.Formats) == 0 {
		return "", fmt.Errorf("harici bağlantıda oynatılabilir medya bulunamadı")
	}
	return finalURL, nil
}

func isHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}
