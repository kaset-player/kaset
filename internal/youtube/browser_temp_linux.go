package youtube

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func browserTempDir() (string, error) {
	var info unix.Statfs_t
	if err := unix.Statfs("/dev/shm", &info); err != nil || info.Type != unix.TMPFS_MAGIC {
		return "", fmt.Errorf("tarayıcı oturumu için bellek tabanlı geçici dizin kullanılamıyor")
	}
	return os.MkdirTemp("/dev/shm", "kaset-ytdlp-")
}
