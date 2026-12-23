package guiapp

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/kaset-player/kaset/internal/core/config"
)

const (
	defaultWindowWidth  float32 = 1120
	defaultWindowHeight float32 = 720
	minWindowWidth      float32 = 720
	minWindowHeight     float32 = 480
)

// ScreenID identifies one primary sidebar screen in kaset-gui.
type ScreenID string

const (
	ScreenSearch   ScreenID = "search"
	ScreenLibrary  ScreenID = "library"
	ScreenRooms    ScreenID = "rooms"
	ScreenSettings ScreenID = "settings"
)

// WindowState persists remembered window dimensions, active screen, and side-panel visibility.
type WindowState struct {
	Width      float32  `json:"width"`
	Height     float32  `json:"height"`
	LastScreen ScreenID `json:"last_screen"`
	SideOpen   bool     `json:"side_open"`
}

func normalizeWindowState(st WindowState) WindowState {
	if st.Width < minWindowWidth || st.Width > 7680 {
		st.Width = defaultWindowWidth
	}
	if st.Height < minWindowHeight || st.Height > 4320 {
		st.Height = defaultWindowHeight
	}
	switch st.LastScreen {
	case ScreenSearch, ScreenLibrary, ScreenRooms, ScreenSettings:
	default:
		st.LastScreen = ScreenSearch
	}
	return st
}

func defaultWindowStatePath() (string, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return "", err
	}
	return filepath.Join(paths.StateDir(), "gui_state.json"), nil
}

// LoadWindowState reads remembered GUI window dimensions and last screen from path (or defaults when absent).
func LoadWindowState(path string) WindowState {
	def := WindowState{
		Width:      defaultWindowWidth,
		Height:     defaultWindowHeight,
		LastScreen: ScreenSearch,
		SideOpen:   false,
	}
	if path == "" {
		var err error
		path, err = defaultWindowStatePath()
		if err != nil {
			return def
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return def
	}
	defer func() { _ = f.Close() }()
	var st WindowState
	if err := json.NewDecoder(io.LimitReader(f, 16<<10)).Decode(&st); err != nil {
		return def
	}
	return normalizeWindowState(st)
}

// SaveWindowState atomically persists GUI window dimensions and last screen.
func SaveWindowState(path string, st WindowState) error {
	st = normalizeWindowState(st)
	if path == "" {
		var err error
		path, err = defaultWindowStatePath()
		if err != nil {
			return err
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".gui-state-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	err = enc.Encode(st)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
