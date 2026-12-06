// Package download runs and finalizes audio downloads.
package download

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kaset-player/kaset/internal/platform"
)

// File describes a finished download.
type File struct {
	ID        string  `json:"id"`
	Path      string  `json:"filepath"`
	Title     string  `json:"title"`
	Artist    string  `json:"artist"`
	Uploader  string  `json:"uploader"`
	Duration  float64 `json:"duration"`
	Thumbnail string  `json:"thumbnail"`
}

// Runner runs one downloader subprocess.
type Runner interface {
	Run(context.Context, ...string) ([]byte, error)
}

// ErrSignInRequired marks yt-dlp diagnostics that explicitly require a YouTube account.
var ErrSignInRequired = errors.New("YouTube oturumu gerekli")

// Fetch downloads and embeds metadata and centered square cover art in a staging directory.
func Fetch(ctx context.Context, runner Runner, dir, url, format, browser string) (File, error) {
	template := filepath.Join(dir, "%(artist,uploader).60B - %(title).120B [%(id)s].%(ext)s")
	args := []string{
		"--ignore-config", "--no-playlist", "--restrict-filenames",
		"-f", "bestaudio/best", "-x", "--audio-format", format,
		"--embed-thumbnail", "--convert-thumbnails", "jpg>png/png>jpg/jpg", "--embed-metadata",
		"--ppa", `ThumbnailsConvertor+ffmpeg_o:-vf "crop='min(iw,ih)':'min(iw,ih)'"`,
		"--output", template, "--print", "after_move:%()j",
	}
	if browser != "" {
		args = append(args, "--cookies-from-browser", browser)
	}
	args = append(args, "--", url)
	output, err := runner.Run(ctx, args...)
	if err != nil {
		if ctx.Err() == nil && signInRequired(err.Error()) {
			err = errors.Join(ErrSignInRequired, err)
		}
		return File{}, fmt.Errorf("ses indirilemedi: %w", err)
	}
	var file File
	if err := json.Unmarshal(output, &file); err != nil {
		return File{}, fmt.Errorf("indirme sonucu okunamadı: %w", err)
	}
	if !filepath.IsAbs(file.Path) || filepath.Dir(filepath.Clean(file.Path)) != dir ||
		filepath.Ext(file.Path) != "."+format || file.Title == "" {
		return File{}, fmt.Errorf("geçersiz indirme yolu veya metadata: %q", file.Path)
	}
	if err := Verify(ctx, file.Path); err != nil {
		return File{}, err
	}
	if file.Artist == "" {
		file.Artist = file.Uploader
	}
	return file, nil
}

// Verify checks that a local download is a regular file with audio and a square attached picture.
func Verify(ctx context.Context, path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("indirilen dosya: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("indirilen dosya geçersiz: %q", path)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file", "-format_whitelist", "mov,mp3,ogg",
		"-show_entries", "stream=codec_type,width,height:stream_disposition=attached_pic",
		"-of", "json", "-i", path).Output()
	if err != nil {
		return fmt.Errorf("gömülü kapak okunamadı: %w", err)
	}
	var probe struct {
		Streams []struct {
			CodecType     string `json:"codec_type"`
			Width, Height int
			Disposition   struct {
				Attached int `json:"attached_pic"`
			}
		}
	}
	if err := json.Unmarshal(output, &probe); err != nil {
		return fmt.Errorf("kapak doğrulanamadı: %w", err)
	}
	audio, squareCover := false, false
	for _, stream := range probe.Streams {
		audio = audio || stream.CodecType == "audio"
		squareCover = squareCover || stream.Disposition.Attached == 1 && stream.Width > 0 && stream.Width == stream.Height
	}
	if audio && squareCover {
		return nil
	}
	return fmt.Errorf("indirilen seste kare gömülü kapak bulunamadı")
}

// Lock prevents overlapping downloads for the same track across processes.
func Lock(ctx context.Context, dir, id string) (*os.File, error) {
	locks := filepath.Join(dir, ".kaset-locks")
	if err := os.MkdirAll(locks, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(filepath.Join(locks, id), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	retry := time.NewTicker(100 * time.Millisecond)
	defer retry.Stop()
	for {
		if err := ctx.Err(); err != nil {
			_ = file.Close()
			return nil, err
		}
		locked, err := platform.TryLockFile(file)
		if locked {
			return file, nil
		}
		if err != nil {
			_ = file.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
		case <-retry.C:
		}
	}
}

// Existing finds a finalized track when a prior run ended before recording it.
func Existing(dir, id string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	suffix := " [" + id + "]"
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if entry.Type().IsRegular() && strings.HasSuffix(strings.TrimSuffix(entry.Name(), ext), suffix) {
			switch ext {
			case ".opus", ".m4a", ".mp3":
				return filepath.Join(dir, entry.Name()), nil
			}
		}
	}
	return "", nil
}

func signInRequired(message string) bool {
	message = strings.ToLower(message)
	for _, reason := range [...]string{
		"sign in to confirm your age",
		"sign in if you've been granted access",
		"this video is private",
		"login required",
		"log in to access this video",
		"join this channel to get access",
		"members-only content",
	} {
		if strings.Contains(message, reason) {
			return true
		}
	}
	return false
}
