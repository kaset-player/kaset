package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var listID = regexp.MustCompile("^[A-Za-z0-9_-]{2,100}$")

// Playlist contains the available videos in YouTube order.
type Playlist struct {
	ID, Title     string
	Entries       []Result
	Authenticated bool
}

// PlaylistID extracts the list identifier from a YouTube URL.
func PlaylistID(input string) (string, error) {
	u, err := url.Parse(input)
	if err == nil && (u.Scheme == "https" || u.Scheme == "http") {
		switch u.Hostname() {
		case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be":
			if id := u.Query().Get("list"); listID.MatchString(id) {
				return id, nil
			}
		}
	}
	return "", fmt.Errorf("geçerli bir YouTube playlist bağlantısı belirtin")
}

// Playlist retrieves a flat list for a validated playlist ID.
func (c *Client) Playlist(ctx context.Context, id string) (Playlist, error) {
	if !listID.MatchString(id) {
		return Playlist{}, fmt.Errorf("geçersiz YouTube playlist kimliği")
	}
	data, err := c.runner.Run(ctx, "--ignore-config", "--flat-playlist", "-J", "--", "https://www.youtube.com/playlist?list="+id)
	if err != nil {
		return Playlist{}, fmt.Errorf("YouTube playlist: %w", err)
	}
	return parsePlaylist(id, data)
}

func parsePlaylist(id string, data []byte) (Playlist, error) {
	return parsePlaylistLimit(id, data, 0)
}

func parsePlaylistLimit(id string, data []byte, limit int) (Playlist, error) {
	var response struct {
		Title   string
		Entries []*entry
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return Playlist{}, fmt.Errorf("playlist bilgileri okunamadı: %w", err)
	}
	if response.Entries == nil {
		return Playlist{}, fmt.Errorf("YouTube yanıtında playlist şarkıları yok")
	}
	if limit > 0 && len(response.Entries) > limit {
		return Playlist{}, ErrPlaylistTooLarge
	}
	result := Playlist{ID: id, Title: response.Title, Entries: []Result{}}
	for _, entry := range response.Entries {
		if entry != nil && videoID.MatchString(entry.ID) && playablePlaylistTitle(entry.Title) {
			result.Entries = append(result.Entries, entry.result())
		}
	}
	return result, nil
}

func playablePlaylistTitle(title string) bool {
	switch strings.ToLower(strings.TrimSpace(title)) {
	case "", "[deleted video]", "[private video]", "[unavailable video]":
		return false
	default:
		return true
	}
}
