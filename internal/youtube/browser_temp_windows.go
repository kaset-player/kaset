package youtube

import "github.com/kaset-player/kaset/internal/i18n"

func browserTempDir() (string, error) {
	return "", i18n.Err("youtube.browser_windows_unsupported")
}
