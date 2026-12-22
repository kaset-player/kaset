package youtube

import (
	"context"
	"encoding/json"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ErrAccountPlaylists indicates that the configured browser session could not load playlists.
var ErrAccountPlaylists = i18n.Err("youtube.account_playlists_err")

// AccountPlaylist identifies a playlist available through the configured YouTube session.
type AccountPlaylist struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// AccountPlaylists lists playlists on YouTube's authenticated playlists page.
func (c *Client) AccountPlaylists(ctx context.Context, browser string) ([]AccountPlaylist, error) {
	data, err := c.accountPlaylistJSON(ctx, browser, "https://www.youtube.com/feed/playlists")
	if err != nil {
		return nil, err
	}
	var response struct {
		Entries *[]struct {
			URL   string
			Title string
			Key   string `json:"ie_key"`
		}
	}
	if json.Unmarshal(data, &response) != nil || response.Entries == nil {
		return nil, ErrAccountPlaylists
	}
	lists := []AccountPlaylist{{ID: "LL", Title: i18n.T("youtube.liked_videos")}, {ID: "WL", Title: i18n.T("youtube.watch_later")}}
	seen := map[string]bool{"LL": true, "WL": true}
	for _, entry := range *response.Entries {
		id, err := PlaylistID(entry.URL)
		if entry.Key != "YoutubeTab" || err != nil || entry.Title == "" || seen[id] {
			continue
		}
		seen[id] = true
		lists = append(lists, AccountPlaylist{ID: id, Title: entry.Title})
	}
	return lists, nil
}

// AccountPlaylistTracks opens a playlist with the browser session held locally.
func (c *Client) AccountPlaylistTracks(ctx context.Context, browser, id string) (Playlist, error) {
	if !listID.MatchString(id) {
		return Playlist{}, ErrAccountPlaylists
	}
	data, err := c.accountPlaylistJSON(ctx, browser, "https://www.youtube.com/playlist?list="+id)
	if err != nil {
		return Playlist{}, err
	}
	playlist, err := parsePlaylist(id, data)
	if err != nil {
		return Playlist{}, ErrAccountPlaylists
	}
	return playlist, nil
}

func (c *Client) accountPlaylistJSON(ctx context.Context, browser, url string) ([]byte, error) {
	if browser == "" {
		return nil, ErrAccountPlaylists
	}
	data, err := c.runner.Run(ctx, "--ignore-config", "--no-cache-dir", "--cookies-from-browser", browser, "--flat-playlist", "-J", "--", url)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, ErrAccountPlaylists
	}
	return data, nil
}
