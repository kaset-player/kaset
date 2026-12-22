package youtube

import (
	"context"
	"strconv"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ErrPlaylistTooLarge reports that a playlist exceeds the caller's entry limit.
var ErrPlaylistTooLarge = i18n.Err("youtube.playlist_too_large")

// RoomPlaylist resolves public and private playlists using only the local runner.
func (c *Client) RoomPlaylist(ctx context.Context, id, browser string, limit int) (Playlist, error) {
	if !listID.MatchString(id) || limit < 1 {
		return Playlist{}, i18n.Err("youtube.room_playlist_invalid")
	}
	address := "https://www.youtube.com/playlist?list=" + id
	flags := []string{"--ignore-config", "--no-cache-dir", "--flat-playlist", "--playlist-end", strconv.Itoa(limit + 1), "-J"}
	data, err := c.runner.Run(ctx, append(flags, "--", address)...)
	authenticated := false
	if err != nil && ctx.Err() == nil && playlistNeedsSignIn(err) {
		if browser == "" {
			return Playlist{}, i18n.Err("youtube.room_playlist_private_no_browser")
		}
		authenticated = true
		data, err = c.runner.Run(ctx, append(flags, "--cookies-from-browser", browser, "--", address)...)
		if err != nil && ctx.Err() == nil {
			return Playlist{}, i18n.Err("youtube.room_playlist_private_browser")
		}
	}
	if ctx.Err() != nil {
		return Playlist{}, ctx.Err()
	}
	if err != nil {
		return Playlist{}, i18n.Errorf("youtube.room_playlist_resolve", err)
	}
	list, err := parsePlaylistLimit(id, data, limit)
	list.Authenticated = err == nil && authenticated
	return list, err
}

func playlistNeedsSignIn(err error) bool {
	text := strings.ToLower(err.Error())
	for _, message := range []string{"sign in", "log in", "login required", "private playlist", "playlist is private", "playlist does not exist", "http error 401"} {
		if strings.Contains(text, message) {
			return true
		}
	}
	return false
}
