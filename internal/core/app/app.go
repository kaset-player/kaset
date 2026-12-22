// Package app coordinates kaset's use cases.
package app

import (
	"context"
	"sync"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// ErrMediaUnavailable marks a media item that the player backend could not open or decode.
var ErrMediaUnavailable = player.ErrMediaUnavailable

// Player re-exports the core backend-agnostic playback interface.
type Player = player.Player

// PlayerState re-exports the playback property snapshot type.
type PlayerState = player.PlayerState

// PlayerEvent re-exports the asynchronous player event type.
type PlayerEvent = player.PlayerEvent

// Service provides kaset's use cases to the user interfaces.
type Service struct {
	youtube       *youtube.Client
	localRunner   localmedia.Runner
	playerStarter player.Starter
	downloadOnce  sync.Once
	downloadSlots chan struct{}
}

// New creates the application service.
func New(client *youtube.Client) *Service {
	return &Service{youtube: client}
}

// SetPlayerStarter overrides the player backend factory (primarily for tests).
func (s *Service) SetPlayerStarter(starter player.Starter) {
	s.playerStarter = starter
}

func (s *Service) startPlayer(ctx context.Context, opts player.Options) (player.Player, error) {
	if s.playerStarter != nil {
		return s.playerStarter(ctx, opts)
	}
	return player.StartMPV(ctx, opts)
}

// Search finds videos matching query.
func (s *Service) Search(ctx context.Context, query string, limit int) ([]youtube.Result, error) {
	if limit == 0 {
		paths, err := config.ResolvePaths()
		if err != nil {
			return nil, err
		}
		settings, err := config.Load(paths.Config)
		if err != nil {
			return nil, err
		}
		limit = settings.SearchLimit
	}
	return s.youtube.Search(ctx, query, limit)
}

// DefaultSearchLimit is the built-in search result limit before configuration.
const DefaultSearchLimit = config.DefaultSearchLimit

// Preferences contains configuration consumed by the UI.
type Preferences struct {
	Volume          int
	MaxDownloads    int
	ThumbProtocol   string
	RoomChatOverlay bool
	Theme           string
	Language        string
	UpdateMode      string
	AudioFormat     string
	MusicDir        string
	BrowserCookies  bool
	ShareLocalHash  bool
}

// Preferences reads the user interface settings.
func (s *Service) Preferences() (Preferences, error) {
	settings, err := loadSettings()
	if err != nil {
		return Preferences{}, err
	}
	return Preferences{
		Volume:          settings.Player.Volume,
		MaxDownloads:    settings.MaxParallelDownloads,
		ThumbProtocol:   settings.Thumbnails.Protocol,
		RoomChatOverlay: settings.Player.RoomChatOverlay,
		Theme:           settings.UI.Theme,
		Language:        settings.UI.Language,
		UpdateMode:      settings.Update.Mode,
		AudioFormat:     settings.AudioFormat,
		MusicDir:        settings.MusicDir,
		BrowserCookies:  settings.YouTube.CookiesFromBrowser != "",
		ShareLocalHash:  settings.LocalMedia.ShareHash,
	}, nil
}

// ApplyLanguage loads config.toml (when valid) and activates ui.language.
func (s *Service) ApplyLanguage() {
	settings, err := loadSettings()
	if err != nil {
		return
	}
	i18n.Set(settings.UI.Language)
}

// SaveTheme persists ui.theme to config.toml.
func (s *Service) SaveTheme(theme string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveUISetting(paths.Config, "theme", theme)
}

// SaveLanguage persists ui.language to config.toml.
func (s *Service) SaveLanguage(lang string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveUISetting(paths.Config, "language", lang)
}

func loadSettings() (config.Settings, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return config.Settings{}, err
	}
	return config.Load(paths.Config)
}
