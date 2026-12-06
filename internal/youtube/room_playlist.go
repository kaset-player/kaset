package youtube

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrPlaylistTooLarge reports that a playlist exceeds the caller's entry limit.
var ErrPlaylistTooLarge = errors.New("playlist parça sınırını aşıyor")

// RoomPlaylist resolves public and private playlists using only the local runner.
func (c *Client) RoomPlaylist(ctx context.Context, id, browser string, limit int) (Playlist, error) {
	if !listID.MatchString(id) || limit < 1 {
		return Playlist{}, fmt.Errorf("YouTube playlist kimliği veya parça sınırı geçersiz")
	}
	address := "https://www.youtube.com/playlist?list=" + id
	flags := []string{"--ignore-config", "--no-cache-dir", "--flat-playlist", "--playlist-end", strconv.Itoa(limit + 1), "-J"}
	data, err := c.runner.Run(ctx, append(flags, "--", address)...)
	authenticated := false
	if err != nil && ctx.Err() == nil && playlistNeedsSignIn(err) {
		if browser == "" {
			return Playlist{}, fmt.Errorf("playlist özel veya erişilemiyor. Bu listeye erişen YouTube hesabının tarayıcı profilini ayarla")
		}
		authenticated = true
		data, err = c.runner.Run(ctx, append(flags, "--cookies-from-browser", browser, "--", address)...)
		if err != nil && ctx.Err() == nil {
			return Playlist{}, fmt.Errorf("playlist özel veya erişilemiyor. Seçili tarayıcı profilinde bu listeye erişen YouTube hesabının açık olduğunu kontrol et")
		}
	}
	if ctx.Err() != nil {
		return Playlist{}, ctx.Err()
	}
	if err != nil {
		return Playlist{}, fmt.Errorf("YouTube playlist çözümlenemedi: %w", err)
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
