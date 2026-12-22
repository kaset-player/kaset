// Package config resolves kaset configuration and paths.
package config

import (
	"os"
	"path/filepath"
)

// NewRuntimeDir creates a private directory for a playback session.
func NewRuntimeDir() (string, error) {
	return os.MkdirTemp(runtimeBase(), "kaset-")
}

func runtimeBase() string {
	if base := os.Getenv("XDG_RUNTIME_DIR"); filepath.IsAbs(base) {
		return base
	}
	if base := os.TempDir(); filepath.IsAbs(base) {
		return base
	}
	return "/tmp"
}
