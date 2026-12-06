package config

import (
	"os"
	"path/filepath"
)

// ThumbnailDir returns the XDG thumbnail cache path.
func ThumbnailDir() (string, error) {
	paths, err := ResolvePaths()
	return paths.Thumbs, err
}

// NewRoomAudioCache creates a private cache directory for one room session.
func NewRoomAudioCache() (string, error) {
	paths, err := ResolvePaths()
	if err != nil {
		return "", err
	}
	parent := filepath.Join(filepath.Dir(paths.Thumbs), "room-audio")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(parent, "session-")
}
