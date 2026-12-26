// Package app coordinates kaset's use cases.
package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"github.com/kaset-player/kaset/internal/core/appdata"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/lock"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/version"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

const (
	// FrontendTUI identifies the terminal / CLI frontend binary ("kaset").
	FrontendTUI = "kaset"
	// FrontendGUI identifies the desktop GUI frontend binary ("kaset-gui").
	FrontendGUI = "kaset-gui"
)

// NewerDataError is returned when the shared data directory was written by a newer schema version.
type NewerDataError = appdata.NewerSchemaError

// AlreadyRunningError is returned when another playback/room frontend instance holds the active lock.
type AlreadyRunningError = lock.AlreadyRunningError

// FrontendLock represents an held single-active-frontend lockfile handle.
type FrontendLock = lock.Handle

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
	frontend      string
	youtube       *youtube.Client
	localRunner   localmedia.Runner
	playerStarter player.Starter
	downloadOnce  sync.Once
	downloadSlots chan struct{}
}

// New creates the application service for the default TUI/CLI frontend.
func New(client *youtube.Client) *Service {
	return &Service{frontend: FrontendTUI, youtube: client}
}

// NewForFrontend creates the application service bound to a named frontend ("kaset" or "kaset-gui").
func NewForFrontend(client *youtube.Client, frontend string) *Service {
	if frontend == "" {
		frontend = FrontendTUI
	}
	return &Service{frontend: frontend, youtube: client}
}

// Frontend returns the active frontend identifier ("kaset" or "kaset-gui").
func (s *Service) Frontend() string {
	if s == nil || s.frontend == "" {
		return FrontendTUI
	}
	return s.frontend
}

// AcquireFrontendLock acquires the exclusive single-active-frontend lockfile in the shared data directory.
func (s *Service) AcquireFrontendLock() (*FrontendLock, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return nil, err
	}
	return lock.Acquire(filepath.Join(paths.DataDir(), lock.DefaultFilename), s.Frontend())
}

// CheckDataDir verifies the shared data directory schema version, running pending migrations
// when older and returning *NewerDataError without modifying data when newer.
func (s *Service) CheckDataDir(ctx context.Context) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return ensureAppData(ctx, paths, s.Frontend())
}

func ensureAppData(ctx context.Context, paths config.Paths, frontend string) error {
	supported := library.SupportedSchemaVersion()
	writer := appdata.WrittenBy{App: frontend, Version: version.Number}
	_, err := appdata.Ensure(ctx, paths.DataDir(), supported, writer, func(ctx context.Context) error {
		db, err := library.Open(ctx, paths.Library)
		if err != nil {
			var newerDB *library.NewerVersionError
			if errors.As(err, &newerDB) {
				return &appdata.NewerSchemaError{
					DataVersion:      newerDB.DatabaseVersion,
					SupportedVersion: newerDB.SupportedVersion,
				}
			}
			return err
		}
		return db.Close()
	})
	return err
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
	Volume             int
	MaxDownloads       int
	ThumbProtocol      string
	RoomChatOverlay    bool
	Equalizer          string
	Theme              string
	Language           string
	UpdateMode         string
	AudioFormat        string
	MusicDir           string
	BrowserCookies     bool
	CookiesFromBrowser string
	ShareLocalHash     bool
	DefaultServer      string
}

// AboutInfo summarizes runtime version, schema version, and shared storage locations.
type AboutInfo struct {
	Version       string
	Frontend      string
	SchemaVersion int
	DataDir       string
	ConfigPath    string
	LibraryPath   string
	MusicDir      string
}

// Preferences reads the user interface settings.
func (s *Service) Preferences() (Preferences, error) {
	settings, err := loadSettings()
	if err != nil {
		return Preferences{}, err
	}
	var defaultServer string
	if servers, err := config.RoomServers(); err == nil && len(servers) > 0 {
		defaultServer = servers[0].URL
	}
	return Preferences{
		Volume:             settings.Player.Volume,
		MaxDownloads:       settings.MaxParallelDownloads,
		ThumbProtocol:      settings.Thumbnails.Protocol,
		RoomChatOverlay:    settings.Player.RoomChatOverlay,
		Equalizer:          settings.Player.Equalizer,
		Theme:              settings.UI.Theme,
		Language:           settings.UI.Language,
		UpdateMode:         settings.Update.Mode,
		AudioFormat:        settings.AudioFormat,
		MusicDir:           settings.MusicDir,
		BrowserCookies:     settings.YouTube.CookiesFromBrowser != "",
		CookiesFromBrowser: settings.YouTube.CookiesFromBrowser,
		ShareLocalHash:     settings.LocalMedia.ShareHash,
		DefaultServer:      defaultServer,
	}, nil
}

// About returns version, supported schema version, and resolved storage paths.
func (s *Service) About() (AboutInfo, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return AboutInfo{}, err
	}
	var musicDir string
	if settings, err := config.Load(paths.Config); err == nil {
		musicDir = settings.MusicDir
	}
	return AboutInfo{
		Version:       version.Number,
		Frontend:      s.Frontend(),
		SchemaVersion: library.SupportedSchemaVersion(),
		DataDir:       paths.DataDir(),
		ConfigPath:    paths.Config,
		LibraryPath:   paths.Library,
		MusicDir:      musicDir,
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

// SaveMusicDir persists music_dir to config.toml.
func (s *Service) SaveMusicDir(dir string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveMusicDir(paths.Config, dir)
}

// SaveBrowserCookies persists youtube.cookies_from_browser to config.toml.
func (s *Service) SaveBrowserCookies(browser string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveBrowserCookies(paths.Config, browser)
}

// SaveUpdateMode persists update.mode ("notify" or "off") to config.toml.
func (s *Service) SaveUpdateMode(mode string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveUpdateMode(paths.Config, mode)
}

// SaveAudioFormat persists audio_format ("opus", "m4a", "mp3") to config.toml.
func (s *Service) SaveAudioFormat(format string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveAudioFormat(paths.Config, format)
}

// SaveEqualizer persists player.equalizer ("flat", "bass", "vocal", "treble") to config.toml.
func (s *Service) SaveEqualizer(eq string) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveEqualizer(paths.Config, eq)
}

// SaveRoomChatOverlay persists player.room_chat_overlay to config.toml.
func (s *Service) SaveRoomChatOverlay(enabled bool) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveRoomChatOverlay(paths.Config, enabled)
}

// SaveShareLocalHash persists local_media.share_hash to config.toml.
func (s *Service) SaveShareLocalHash(enabled bool) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveShareLocalHash(paths.Config, enabled)
}

// SaveMaxParallelDownloads persists max_parallel_downloads to config.toml.
func (s *Service) SaveMaxParallelDownloads(n int) error {
	paths, err := config.ResolvePaths()
	if err != nil {
		return err
	}
	return config.SaveMaxParallelDownloads(paths.Config, n)
}

func loadSettings() (config.Settings, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return config.Settings{}, err
	}
	return config.Load(paths.Config)
}
