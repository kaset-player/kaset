package localmedia

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// ErrNotDirectory indicates the configured path is not an accessible directory.
var ErrNotDirectory = i18n.Err("localmedia.not_directory")

// LocalIDPrefix prefixes all local media track identifiers.
const LocalIDPrefix = "local-"

var allowedExtensions = map[string]bool{
	".mp3":  true,
	".flac": true,
	".ogg":  true,
	".opus": true,
	".m4a":  true,
	".aac":  true,
	".wav":  true,
}

// IsAllowedExtension reports whether path has a supported audio file extension.
func IsAllowedExtension(path string) bool {
	return allowedExtensions[strings.ToLower(filepath.Ext(path))]
}

// LocalID returns a deterministic track ID for a canonical local file path.
func LocalID(absPath string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(absPath)))
	return LocalIDPrefix + hex.EncodeToString(sum[:8])
}

// IsLocalID reports whether id is a valid local media track identifier.
func IsLocalID(id string) bool {
	if !strings.HasPrefix(id, LocalIDPrefix) {
		return false
	}
	rest := strings.TrimPrefix(id, LocalIDPrefix)
	if len(rest) != 16 {
		return false
	}
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}

// ExistingFile holds previously indexed file metadata for incremental scans.
type ExistingFile struct {
	ID      string
	Size    int64
	ModTime int64
}

// ScannedTrack is one newly discovered or updated local audio file.
type ScannedTrack struct {
	ID          string
	Path        string
	Title       string
	Artist      string
	Album       string
	DurationSec float64
	Size        int64
	ModTime     int64
	ThumbPath   string
}

// ScanResult summarizes a folder scan pass.
type ScanResult struct {
	Added     int
	Updated   int
	Skipped   int
	Failed    int
	Tracks    []ScannedTrack
	SeenPaths map[string]bool
}

// CanonicalFolder resolves and validates a user-supplied folder path.
func CanonicalFolder(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", ErrNotDirectory
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", i18n.Errorf("localmedia.folder_resolve", err)
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", i18n.Errorf("localmedia.folder_access", err)
	}
	info, err := os.Stat(realPath)
	if err != nil || !info.IsDir() {
		return "", ErrNotDirectory
	}
	return filepath.Clean(realPath), nil
}

// ScanFolder walks root for supported audio files, skipping unchanged entries
// and rejecting symlinks that resolve outside root.
func ScanFolder(ctx context.Context, runner Runner, root string, existing map[string]ExistingFile, coverCacheDir string) (ScanResult, error) {
	realRoot, err := CanonicalFolder(root)
	if err != nil {
		return ScanResult{}, err
	}
	res := ScanResult{SeenPaths: make(map[string]bool)}
	walkErr := filepath.WalkDir(realRoot, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, symErr := filepath.EvalSymlinks(path)
			if symErr != nil || !isWithinRoot(realRoot, target) {
				return nil
			}
			info, statErr := os.Stat(target)
			if statErr != nil || info.IsDir() || !info.Mode().IsRegular() {
				return nil
			}
			return scanSingleFile(ctx, runner, path, info, existing, coverCacheDir, &res)
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil {
			return nil
		}
		return scanSingleFile(ctx, runner, path, info, existing, coverCacheDir, &res)
	})
	if walkErr != nil {
		return res, walkErr
	}
	return res, nil
}

func scanSingleFile(ctx context.Context, runner Runner, path string, info fs.FileInfo, existing map[string]ExistingFile, coverCacheDir string, res *ScanResult) error {
	if !IsAllowedExtension(path) {
		return nil
	}
	cleanPath := filepath.Clean(path)
	res.SeenPaths[cleanPath] = true
	size := info.Size()
	mtime := info.ModTime().Unix()

	ex, known := existing[cleanPath]
	if known && ex.Size == size && ex.ModTime == mtime {
		res.Skipped++
		return nil
	}

	meta, err := Probe(ctx, runner, cleanPath)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		res.Failed++
		return nil
	}

	id := LocalID(cleanPath)
	if known && ex.ID != "" {
		id = ex.ID
	}
	thumb := FindCover(ctx, runner, cleanPath, coverCacheDir, id, meta.HasCover)
	res.Tracks = append(res.Tracks, ScannedTrack{
		ID:          id,
		Path:        cleanPath,
		Title:       meta.Title,
		Artist:      meta.Artist,
		Album:       meta.Album,
		DurationSec: meta.DurationSec,
		Size:        size,
		ModTime:     mtime,
		ThumbPath:   thumb,
	})
	if known {
		res.Updated++
	} else {
		res.Added++
	}
	return nil
}

func isWithinRoot(root, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}
