package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// SaveUISetting atomically updates a single key under [ui] in config.toml while
// preserving existing sections, settings, and comments.
func SaveUISetting(path, key, value string) error {
	switch key {
	case "theme":
		switch value {
		case "default", "dark", "light", "high-contrast":
		default:
			return i18n.Errorf("config.theme_invalid", path)
		}
	case "language":
		value = strings.ToLower(strings.TrimSpace(value))
		if value != "auto" && !i18n.Supported(value) {
			return i18n.Errorf("config.language_invalid", strings.Join(i18n.AvailableLanguages(), ", "), path)
		}
	default:
		return fmt.Errorf("unsupported ui setting: %q", key)
	}

	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLSectionKey(string(raw), "ui", key, value)
	return writeAndValidateTOML(path, updated)
}

// SaveMusicDir atomically updates the root music_dir setting in config.toml.
func SaveMusicDir(path, dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return i18n.Errorf("config.music_dir_abs", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLRootKey(string(raw), "music_dir", dir)
	return writeAndValidateTOML(path, updated)
}

// SaveBrowserCookies atomically updates [youtube] cookies_from_browser in config.toml.
func SaveBrowserCookies(path, browser string) error {
	browser = strings.TrimSpace(browser)
	if !validBrowser(browser) {
		return i18n.Errorf("config.browser_cookies_invalid", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLSectionKey(string(raw), "youtube", "cookies_from_browser", browser)
	return writeAndValidateTOML(path, updated)
}

// SaveUpdateMode atomically updates [update] mode ("notify" or "off") in config.toml.
func SaveUpdateMode(path, mode string) error {
	mode = strings.ToLower(strings.TrimSpace(mode))
	switch mode {
	case "notify", "off":
	default:
		return i18n.Errorf("config.update_mode_invalid", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLSectionKey(string(raw), "update", "mode", mode)
	return writeAndValidateTOML(path, updated)
}

// SaveAudioFormat atomically updates root audio_format ("opus", "m4a", "mp3") in config.toml.
func SaveAudioFormat(path, format string) error {
	format = strings.ToLower(strings.TrimSpace(format))
	if !AudioFormat(format) {
		return i18n.Errorf("config.audio_format_invalid", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLRootKey(string(raw), "audio_format", format)
	return writeAndValidateTOML(path, updated)
}

// SaveEqualizer atomically updates [player] equalizer ("flat", "bass", "vocal", "treble") in config.toml.
func SaveEqualizer(path, eq string) error {
	eq = strings.ToLower(strings.TrimSpace(eq))
	switch eq {
	case "flat", "bass", "vocal", "treble":
	default:
		return i18n.Errorf("config.equalizer_invalid", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLSectionKey(string(raw), "player", "equalizer", eq)
	return writeAndValidateTOML(path, updated)
}

// SaveRoomChatOverlay atomically updates [player] room_chat_overlay in config.toml.
func SaveRoomChatOverlay(path string, enabled bool) error {
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLSectionRaw(string(raw), "player", "room_chat_overlay", fmt.Sprintf("%t", enabled))
	return writeAndValidateTOML(path, updated)
}

// SaveShareLocalHash atomically updates [local_media] share_hash in config.toml.
func SaveShareLocalHash(path string, enabled bool) error {
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLSectionRaw(string(raw), "local_media", "share_hash", fmt.Sprintf("%t", enabled))
	return writeAndValidateTOML(path, updated)
}

// SaveMaxParallelDownloads atomically updates root max_parallel_downloads in config.toml.
func SaveMaxParallelDownloads(path string, n int) error {
	if n < 1 {
		return i18n.Errorf("config.downloads_volume_invalid", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return i18n.Errorf("config.read_failed", path, err)
	}
	updated := upsertTOMLRootRaw(string(raw), "max_parallel_downloads", fmt.Sprintf("%d", n))
	return writeAndValidateTOML(path, updated)
}

func writeAndValidateTOML(path, updated string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".config-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := tmp.WriteString(updated); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Validate the resulting config before replacing the user's file.
	if _, err := Load(tmpPath); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func upsertTOMLRootKey(content, key, value string) string {
	return upsertTOMLRootRaw(content, key, fmt.Sprintf("%q", value))
}

func upsertTOMLRootRaw(content, key, rawVal string) string {
	line := fmt.Sprintf("%s = %s", key, rawVal)
	if strings.TrimSpace(content) == "" {
		return line + "\n"
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	firstSection := -1
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "[") {
			firstSection = i
			break
		}
		if matchesTOMLKey(trimmed, key) {
			lines[i] = line
			return strings.Join(lines, "\n") + "\n"
		}
	}
	if firstSection == -1 {
		lines = append(lines, line)
		return strings.Join(lines, "\n") + "\n"
	}
	out := make([]string, 0, len(lines)+2)
	out = append(out, lines[:firstSection]...)
	out = append(out, line, "")
	out = append(out, lines[firstSection:]...)
	return strings.Join(out, "\n") + "\n"
}

func upsertTOMLSectionKey(content, section, key, value string) string {
	return upsertTOMLSectionRaw(content, section, key, fmt.Sprintf("%q", value))
}

func upsertTOMLSectionRaw(content, section, key, rawVal string) string {
	line := fmt.Sprintf("%s = %s", key, rawVal)
	header := "[" + section + "]"
	if strings.TrimSpace(content) == "" {
		return header + "\n" + line + "\n"
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	inSection := false
	sectionEnd := -1
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "[[") {
			if inSection {
				sectionEnd = i
				break
			}
			if trimmed == header {
				inSection = true
			}
			continue
		}
		if inSection && matchesTOMLKey(trimmed, key) {
			lines[i] = line
			return strings.Join(lines, "\n") + "\n"
		}
	}
	if inSection {
		if sectionEnd == -1 {
			lines = append(lines, line)
		} else {
			out := make([]string, 0, len(lines)+1)
			out = append(out, lines[:sectionEnd]...)
			out = append(out, line)
			out = append(out, lines[sectionEnd:]...)
			lines = out
		}
		return strings.Join(lines, "\n") + "\n"
	}
	lines = append(lines, "", header, line)
	return strings.Join(lines, "\n") + "\n"
}

func matchesTOMLKey(trimmedLine, key string) bool {
	if strings.HasPrefix(trimmedLine, "#") {
		return false
	}
	left, _, ok := strings.Cut(trimmedLine, "=")
	return ok && strings.TrimSpace(left) == key
}
