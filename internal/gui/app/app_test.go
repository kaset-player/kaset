package guiapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	coreapp "github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/appdata"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/lock"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

func TestPreflightRefusesSecondInstanceAndNewerSchemaUntouched(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}

	// 1. Newer schema version in meta.json: returns NewerDataError dialog payload and leaves data untouched.
	futureMeta := appdata.Meta{
		SchemaVersion: library.SupportedSchemaVersion() + 2,
		WrittenBy:     appdata.WrittenBy{App: "kaset", Version: "9.0.0"},
	}
	if err := appdata.Write(paths.DataDir(), futureMeta); err != nil {
		t.Fatal(err)
	}
	svc := coreapp.NewForFrontend(nil, coreapp.FrontendGUI)
	res := Preflight(context.Background(), svc, false)
	var newer *coreapp.NewerDataError
	if !errors.As(res.Err, &newer) {
		t.Fatalf("expected *NewerDataError, got %T (%v)", res.Err, res.Err)
	}
	if res.DialogTitle != "Update Required" || !strings.Contains(res.DialogBody, "update") {
		t.Fatalf("unexpected schema dialog: title=%q body=%q", res.DialogTitle, res.DialogBody)
	}
	if _, statErr := os.Stat(paths.Library); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("library.db must not be touched when schema is newer")
	}

	// Remove future meta.json so lock exclusion can be tested cleanly.
	if err := os.Remove(appdata.MetaPath(paths.DataDir())); err != nil {
		t.Fatal(err)
	}

	// 2. Lock held by another open file handle: second instance refuses cleanly with exact message.
	lockPath := filepath.Join(paths.DataDir(), lock.DefaultFilename)
	holder, err := lock.Acquire(lockPath, coreapp.FrontendTUI)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Close() }()

	res2 := Preflight(context.Background(), svc, false)
	var already *coreapp.AlreadyRunningError
	if !errors.As(res2.Err, &already) {
		t.Fatalf("expected *AlreadyRunningError, got %T (%v)", res2.Err, res2.Err)
	}
	if !strings.HasPrefix(res2.DialogBody, "kaset is already running (kaset, pid ") {
		t.Fatalf("unexpected lock dialog body: %q", res2.DialogBody)
	}
}

func TestShellPersistsWindowSizeLastScreenAndUnreadBadge(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())

	statePath := filepath.Join(t.TempDir(), "gui_state.json")
	if err := SaveWindowState(statePath, WindowState{
		Width:      1280,
		Height:     800,
		LastScreen: ScreenRooms,
		SideOpen:   true,
	}); err != nil {
		t.Fatal(err)
	}

	a := test.NewApp()
	defer a.Quit()
	svc := coreapp.NewForFrontend(nil, coreapp.FrontendGUI)
	// Fyne's headless test driver executes fyne.Do inline on the caller's goroutine.
	// Queue UI callbacks onto a channel and drain them on the test goroutine so
	// background Refresh() calls never race with w.SetContent().
	uiQueue := make(chan func(), 128)
	br := bridge.New(context.Background(), svc, func(fn func()) {
		select {
		case uiQueue <- fn:
		default:
		}
	})
	defer br.Close()

	shell := NewShell(a, br, statePath)
	for len(uiQueue) > 0 {
		(<-uiQueue)()
	}
	if shell.ActiveScreen() != ScreenRooms {
		t.Fatalf("expected remembered screen %q, got %q", ScreenRooms, shell.ActiveScreen())
	}
	shell.SetRoomUnread(3)
	if got := shell.screenLabel(ScreenRooms); got != "Rooms (3)" {
		t.Fatalf("expected unread badge Rooms (3), got %q", got)
	}

	shell.SelectScreen(ScreenLibrary)
	shell.Window().Resize(fyne.NewSize(1360, 840))
	shell.SaveAndClose()

	reloaded := LoadWindowState(statePath)
	if reloaded.LastScreen != ScreenLibrary || !reloaded.SideOpen {
		t.Fatalf("unexpected persisted WindowState: %+v", reloaded)
	}
}
