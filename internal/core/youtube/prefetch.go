package youtube

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

const maxPrefetchBytes = 32 << 20

// PrefetchAudio writes one bounded, audio-only stream directly to disk.
func PrefetchAudio(ctx context.Context, id, destination string) error {
	if !videoID.MatchString(id) {
		return i18n.Err("youtube.prefetch_invalid_id")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	file, err := os.CreateTemp(filepath.Dir(destination), ".audio-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()
	cmd := exec.CommandContext(ctx, "yt-dlp", "--ignore-config", "--no-cache-dir",
		"--no-playlist", "--quiet", "--no-warnings", "--match-filter", "!is_live",
		"--max-filesize", "32M", "-f", "bestaudio[protocol=https]", "-o", "-", "--", WatchURL(id))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = file.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		_ = file.Close()
		return err
	}
	closePipe := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer closePipe()
	written, copyErr := io.CopyN(file, stdout, maxPrefetchBytes+1)
	if !errors.Is(copyErr, io.EOF) {
		cancel()
	}
	waitErr := cmd.Wait()
	closeErr := file.Close()
	if written > maxPrefetchBytes {
		return i18n.Err("youtube.prefetch_size_limit")
	}
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		return copyErr
	}
	if err := errors.Join(waitErr, closeErr); err != nil {
		return err
	}
	if written == 0 {
		return i18n.Err("youtube.prefetch_failed")
	}
	return os.Rename(file.Name(), destination)
}
