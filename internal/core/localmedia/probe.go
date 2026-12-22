// Package localmedia scans user-configured folders for local audio files,
// extracts metadata via ffprobe/ffmpeg, and matches local tracks safely.
package localmedia

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ErrUnsupportedFormat indicates a file extension outside the audio whitelist.
var ErrUnsupportedFormat = i18n.Err("localmedia.unsupported_format")

// ErrNoAudioStream indicates ffprobe found no audio stream in the file.
var ErrNoAudioStream = i18n.Err("localmedia.no_audio_stream")

// Runner executes external media tools (ffprobe, ffmpeg).
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type execRunner struct{}

// DefaultRunner returns the production Runner backed by os/exec.
func DefaultRunner() Runner { return execRunner{} }

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Output()
}

// Metadata describes audio tags and properties extracted from a local file.
type Metadata struct {
	Title       string
	Artist      string
	Album       string
	DurationSec float64
	DurationMS  int64
	HasAudio    bool
	HasCover    bool
}

type ffprobeOutput struct {
	Streams []ffprobeStream `json:"streams"`
	Format  ffprobeFormat   `json:"format"`
}

type ffprobeStream struct {
	CodecType   string            `json:"codec_type"`
	Disposition map[string]int    `json:"disposition"`
	Tags        map[string]string `json:"tags"`
}

type ffprobeFormat struct {
	Duration string            `json:"duration"`
	Tags     map[string]string `json:"tags"`
}

// Probe inspects a local audio file with ffprobe and returns its metadata.
func Probe(ctx context.Context, runner Runner, path string) (Metadata, error) {
	if !IsAllowedExtension(path) {
		return Metadata{}, ErrUnsupportedFormat
	}
	if runner == nil {
		runner = DefaultRunner()
	}
	out, err := runner.Run(ctx, "ffprobe",
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		"--", path,
	)
	if err != nil {
		return Metadata{}, fmt.Errorf("ffprobe: %w", err)
	}
	return parseFFprobe(out, path)
}

func parseFFprobe(data []byte, path string) (Metadata, error) {
	var raw ffprobeOutput
	if err := json.Unmarshal(data, &raw); err != nil {
		return Metadata{}, fmt.Errorf("ffprobe json: %w", err)
	}
	var meta Metadata
	tags := make(map[string]string)
	for k, v := range raw.Format.Tags {
		tags[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	for _, st := range raw.Streams {
		if st.CodecType == "audio" {
			meta.HasAudio = true
			for k, v := range st.Tags {
				lk := strings.ToLower(strings.TrimSpace(k))
				if tags[lk] == "" {
					tags[lk] = strings.TrimSpace(v)
				}
			}
		}
		if st.Disposition["attached_pic"] == 1 {
			meta.HasCover = true
		}
	}
	if !meta.HasAudio {
		return Metadata{}, ErrNoAudioStream
	}
	if raw.Format.Duration != "" {
		if dur, err := strconv.ParseFloat(strings.TrimSpace(raw.Format.Duration), 64); err == nil && dur > 0 {
			meta.DurationSec = dur
			meta.DurationMS = int64(dur * 1000)
		}
	}
	meta.Title = tags["title"]
	if meta.Title == "" {
		base := filepath.Base(path)
		meta.Title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	meta.Artist = tags["artist"]
	if meta.Artist == "" {
		meta.Artist = tags["album_artist"]
	}
	meta.Album = tags["album"]
	return meta, nil
}

var folderCoverNames = []string{
	"cover.jpg", "cover.jpeg", "cover.png",
	"folder.jpg", "folder.jpeg", "folder.png",
	"Cover.jpg", "Cover.png", "Folder.jpg", "Folder.png",
}

// FindCover locates a cover image in the track's directory or extracts an
// embedded cover into cacheDir via ffmpeg.
func FindCover(ctx context.Context, runner Runner, audioPath, cacheDir, trackID string, hasEmbedded bool) string {
	dir := filepath.Dir(audioPath)
	for _, name := range folderCoverNames {
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return candidate
		}
	}
	if !hasEmbedded || cacheDir == "" || trackID == "" {
		return ""
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return ""
	}
	outPath := filepath.Join(cacheDir, trackID+".jpg")
	if info, err := os.Stat(outPath); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		return outPath
	}
	if runner == nil {
		runner = DefaultRunner()
	}
	_, err := runner.Run(ctx, "ffmpeg",
		"-v", "error",
		"-y",
		"-i", audioPath,
		"-an",
		"-vcodec", "mjpeg",
		"-frames:v", "1",
		"--", outPath,
	)
	if err != nil {
		_ = os.Remove(outPath)
		return ""
	}
	if info, err := os.Stat(outPath); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		return outPath
	}
	return ""
}

// ComputeSHA256 computes the lowercase hex SHA-256 digest of a file, honoring ctx.
func ComputeSHA256(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", i18n.Errorf("localmedia.file_open", err)
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	buf := make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, readErr := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return "", i18n.Errorf("localmedia.file_read", readErr)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
