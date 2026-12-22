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

func upsertTOMLSectionKey(content, section, key, value string) string {
	line := fmt.Sprintf("%s = %q", key, value)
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
