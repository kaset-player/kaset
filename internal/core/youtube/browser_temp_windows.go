package youtube

import "github.com/kaset-player/kaset/internal/core/i18n"

func browserTempDir() (string, error) {
	return "", i18n.Err("youtube.browser_windows_unsupported")
}
