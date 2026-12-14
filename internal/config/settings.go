package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/kaset-player/kaset/internal/i18n"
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

// ResolvePaths resolves the XDG locations without creating any files.
func ResolvePaths() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("ev dizini bulunamadı: %w", err)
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
		return Settings{}, fmt.Errorf("yapılandırma okunamadı %q: %w", path, err)
	}
	if settings.SearchLimit < 1 {
		return Settings{}, fmt.Errorf("yapılandırmada search_limit pozitif olmalı: %q", path)
	}
	if !AudioFormat(settings.AudioFormat) {
		return Settings{}, fmt.Errorf("yapılandırmada audio_format opus, m4a veya mp3 olmalı: %q", path)
	}
	if strings.HasPrefix(settings.MusicDir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return Settings{}, err
		}
		settings.MusicDir = filepath.Join(home, settings.MusicDir[2:])
	}
	if !filepath.IsAbs(settings.MusicDir) {
		return Settings{}, fmt.Errorf("music_dir mutlak bir yol olmalı: %q", path)
	}
	if settings.MaxParallelDownloads < 1 || settings.Player.Volume < 0 || settings.Player.Volume > 100 {
		return Settings{}, fmt.Errorf("max_parallel_downloads ve player.volume ayarları geçersiz: %q", path)
	}
	switch settings.Thumbnails.Protocol {
	case "auto", "kitty", "sixel", "symbols", "off":
	default:
		return Settings{}, fmt.Errorf("thumbnails.protocol ayarı geçersiz: %q", path)
	}
	switch settings.Player.Equalizer {
	case "flat", "bass", "vocal", "treble":
	default:
		return Settings{}, fmt.Errorf("player.equalizer flat, bass, vocal veya treble olmalı: %q", path)
	}
	switch settings.Update.Mode {
	case "notify", "off":
	default:
		return Settings{}, fmt.Errorf("update.mode notify veya off olmalı: %q", path)
	}
	switch settings.UI.Theme {
	case "default", "dark", "light", "high-contrast":
	default:
		return Settings{}, fmt.Errorf("ui.theme default, dark, light veya high-contrast olmalı: %q", path)
	}
	settings.UI.Language = strings.ToLower(strings.TrimSpace(settings.UI.Language))
	if settings.UI.Language == "" {
		settings.UI.Language = "auto"
	}
	if settings.UI.Language != "auto" && !i18n.Supported(settings.UI.Language) {
		return Settings{}, fmt.Errorf("ui.language auto, %s olmalı: %q", strings.Join(i18n.AvailableLanguages(), ", "), path)
	}
	settings.YouTube.CookiesFromBrowser = strings.TrimSpace(settings.YouTube.CookiesFromBrowser)
	if !validBrowser(settings.YouTube.CookiesFromBrowser) {
		return Settings{}, fmt.Errorf("youtube.cookies_from_browser geçersiz: %q", path)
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
