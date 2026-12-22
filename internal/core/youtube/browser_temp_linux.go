package youtube

import (
	"os"

	"golang.org/x/sys/unix"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

func browserTempDir() (string, error) {
	var info unix.Statfs_t
	if err := unix.Statfs("/dev/shm", &info); err != nil || info.Type != unix.TMPFS_MAGIC {
		return "", i18n.Err("youtube.browser_tmpfs_unavailable")
	}
	return os.MkdirTemp("/dev/shm", "kaset-ytdlp-")
}
