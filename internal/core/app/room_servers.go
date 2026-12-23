package app

import (
	"context"
	"net/url"
	"strings"
	"unicode"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/room"
)

// RoomServer is one saved lobby profile.
type RoomServer = config.RoomServer

// RoomServers lists the locally saved lobby profiles.
func (s *Service) RoomServers() ([]RoomServer, error) {
	return config.RoomServers()
}

// SaveRoomServer validates and saves a lobby profile without storing its credentials.
func (s *Service) SaveRoomServer(ctx context.Context, profile RoomServer) error {
	base, err := room.BaseURL(strings.TrimSpace(profile.URL))
	if err != nil {
		return err
	}
	if len(base) > 512 {
		return i18n.Err("app.server_url_too_long")
	}
	address, err := url.Parse(base)
	if err != nil {
		return err
	}
	address.Host = strings.ToLower(address.Host)
	profile.URL = address.String()
	profile.Name = strings.TrimSpace(profile.Name)
	profile.Username = strings.TrimSpace(profile.Username)
	if len(profile.Name) > 80 || len(profile.Username) > 64 ||
		strings.ContainsFunc(profile.Name+profile.Username, invalidProfileCharacter) {
		return i18n.Err("app.server_or_user_invalid")
	}
	return config.SaveRoomServer(ctx, profile)
}

// SetDefaultRoomServer validates and promotes a server URL to index 0 of servers.json.
func (s *Service) SetDefaultRoomServer(ctx context.Context, rawURL string) error {
	base, err := room.BaseURL(strings.TrimSpace(rawURL))
	if err != nil {
		return err
	}
	if len(base) > 512 {
		return i18n.Err("app.server_url_too_long")
	}
	address, err := url.Parse(base)
	if err != nil {
		return err
	}
	address.Host = strings.ToLower(address.Host)
	return config.SetDefaultRoomServer(ctx, RoomServer{URL: address.String()})
}

func invalidProfileCharacter(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}
