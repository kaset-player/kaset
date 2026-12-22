package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// DefaultSearchLimit is used when neither the flag nor configuration sets it.
const DefaultSearchLimit = 20

// Paths contains kaset's persistent and temporary locations.
type Paths struct {
	Config  string `json:"config"`
	Library string `json:"library"`
	Thumbs  string `json:"thumbs"`
	Log     string `json:"log"`
	Runtime string `json:"runtime"`
}

// DataDir returns the shared persistent application data directory.
func (p Paths) DataDir() string {
	return filepath.Dir(p.Library)
}

// StateDir returns the shared persistent application state directory.
func (p Paths) StateDir() string {
	return filepath.Dir(p.Log)
}

// ResolvePaths resolves the XDG locations without creating any files.
func ResolvePaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, i18n.Errorf("config.home_dir_not_found", err)
	}
	return Paths{
		Config:  filepath.Join(xdgBase("XDG_CONFIG_HOME", home, ".config"), "kaset", "config.toml"),
		Library: filepath.Join(xdgBase("XDG_DATA_HOME", home, ".local/share"), "kaset", "library.db"),
		Thumbs:  filepath.Join(xdgBase("XDG_CACHE_HOME", home, ".cache"), "kaset", "thumbs"),
		Log:     filepath.Join(xdgBase("XDG_STATE_HOME", home, ".local/state"), "kaset", "kaset.log"),
		Runtime: runtimeBase(),
	}, nil
}

func xdgBase(name, home, fallback string) string {
	if path := os.Getenv(name); filepath.IsAbs(path) {
		return path
	}
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if name == "XDG_CONFIG_HOME" {
			base = os.Getenv("APPDATA")
		}
		if filepath.IsAbs(base) {
			if name == "XDG_CACHE_HOME" {
				return filepath.Join(base, "Cache")
			}
			if name == "XDG_STATE_HOME" {
				return filepath.Join(base, "State")
			}
			return base
		}
	}
	return filepath.Join(home, fallback)
}

// Settings contains the settings supported by the current application.
type Settings struct {
	YouTube struct {
		CookiesFromBrowser string `toml:"cookies_from_browser"`
	} `toml:"youtube"`
	MaxParallelDownloads int `toml:"max_parallel_downloads"`
	Player               struct {
		Volume          int      `toml:"volume"`
		RoomChatOverlay bool     `toml:"room_chat_overlay"`
		ExtraArgs       []string `toml:"mpv_extra_args"`
		Equalizer       string   `toml:"equalizer"`
	} `toml:"player"`
	Thumbnails struct {
		Protocol string `toml:"protocol"`
	} `toml:"thumbnails"`
	Update struct {
		Mode string `toml:"mode"`
	} `toml:"update"`
	UI struct {
		Theme    string `toml:"theme"`
		Language string `toml:"language"`
	} `toml:"ui"`
	LocalMedia struct {
		ShareHash bool `toml:"share_hash"`
	} `toml:"local_media"`
	MusicDir    string `toml:"music_dir"`
	AudioFormat string `toml:"audio_format"`
	SearchLimit int    `toml:"search_limit"`
}

// Load reads config.toml over the built-in defaults.
func Load(path string) (Settings, error) {
	settings := Settings{SearchLimit: DefaultSearchLimit, AudioFormat: "opus", MusicDir: "~/Music/kaset"}
	settings.MaxParallelDownloads = 2
	settings.Player.Volume = 70
	settings.Player.RoomChatOverlay = true
	settings.Player.Equalizer = "flat"
	settings.Thumbnails.Protocol = "auto"
	settings.Update.Mode = "notify"
	settings.UI.Theme = "default"
	settings.UI.Language = "auto"
	settings.LocalMedia.ShareHash = true
	if _, err := toml.DecodeFile(path, &settings); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Settings{}, i18n.Errorf("config.read_failed", path, err)
	}
	if settings.SearchLimit < 1 {
		return Settings{}, i18n.Errorf("config.search_limit_positive", path)
	}
	if !AudioFormat(settings.AudioFormat) {
		return Settings{}, i18n.Errorf("config.audio_format_invalid", path)
	}
	if strings.HasPrefix(settings.MusicDir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return Settings{}, err
		}
		settings.MusicDir = filepath.Join(home, settings.MusicDir[2:])
	}
	if !filepath.IsAbs(settings.MusicDir) {
		return Settings{}, i18n.Errorf("config.music_dir_abs", path)
	}
	if settings.MaxParallelDownloads < 1 || settings.Player.Volume < 0 || settings.Player.Volume > 100 {
		return Settings{}, i18n.Errorf("config.downloads_volume_invalid", path)
	}
	switch settings.Thumbnails.Protocol {
	case "auto", "kitty", "sixel", "symbols", "off":
	default:
		return Settings{}, i18n.Errorf("config.thumb_protocol_invalid", path)
	}
	switch settings.Player.Equalizer {
	case "flat", "bass", "vocal", "treble":
	default:
		return Settings{}, i18n.Errorf("config.equalizer_invalid", path)
	}
	switch settings.Update.Mode {
	case "notify", "off":
	default:
		return Settings{}, i18n.Errorf("config.update_mode_invalid", path)
	}
	switch settings.UI.Theme {
	case "default", "dark", "light", "high-contrast":
	default:
		return Settings{}, i18n.Errorf("config.theme_invalid", path)
	}
	settings.UI.Language = strings.ToLower(strings.TrimSpace(settings.UI.Language))
	if settings.UI.Language == "" {
		settings.UI.Language = "auto"
	}
	if settings.UI.Language != "auto" && !i18n.Supported(settings.UI.Language) {
		return Settings{}, i18n.Errorf("config.language_invalid", strings.Join(i18n.AvailableLanguages(), ", "), path)
	}
	settings.YouTube.CookiesFromBrowser = strings.TrimSpace(settings.YouTube.CookiesFromBrowser)
	if !validBrowser(settings.YouTube.CookiesFromBrowser) {
		return Settings{}, i18n.Errorf("config.browser_cookies_invalid", path)
	}
	settings.MusicDir = filepath.Clean(settings.MusicDir)
	return settings, nil
}

// AudioFormat reports whether the format supports audio and cover embedding.
func AudioFormat(format string) bool {
	return format == "opus" || format == "m4a" || format == "mp3"
}

func validBrowser(value string) bool {
	if value == "" {
		return true
	}
	if len(value) > 512 || strings.ContainsFunc(value, unicode.IsControl) {
		return false
	}
	name, _, _ := strings.Cut(value, ":")
	name, _, _ = strings.Cut(name, "+")
	switch name {
	case "brave", "chrome", "chromium", "edge", "firefox", "opera", "vivaldi", "whale":
		return true
	default:
		return false
	}
}
