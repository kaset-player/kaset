package guiapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	coreapp "github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/gui/assets"
	"github.com/kaset-player/kaset/internal/gui/bridge"
	guilibrary "github.com/kaset-player/kaset/internal/gui/ui/library"
	"github.com/kaset-player/kaset/internal/gui/ui/playerbar"
	"github.com/kaset-player/kaset/internal/gui/ui/rooms"
	"github.com/kaset-player/kaset/internal/gui/ui/search"
	"github.com/kaset-player/kaset/internal/gui/ui/settings"
	"github.com/kaset-player/kaset/internal/gui/ui/sidepanel"
)

// PreflightResult classifies startup guard checks before opening the main window.
type PreflightResult struct {
	Lock        *coreapp.FrontendLock
	DialogTitle string
	DialogBody  string
	Err         error
}

// Preflight executes the strict startup sequence:
// 1. Acquire single-active-frontend lock ("kaset-gui").
// 2. Validate shared data directory schema version (meta.json) without touching data if newer.
// 3. Check external media tools (mpv, yt-dlp, ffmpeg, ffprobe).
func Preflight(ctx context.Context, svc *coreapp.Service, requireTools bool) PreflightResult {
	guard, err := svc.AcquireFrontendLock()
	if err != nil {
		return PreflightResult{
			DialogTitle: i18n.T("gui.dialog_lock_title"),
			DialogBody:  err.Error(),
			Err:         err,
		}
	}
	if err := svc.CheckDataDir(ctx); err != nil {
		_ = guard.Close()
		title := i18n.T("gui.dialog_error_title")
		var newer *coreapp.NewerDataError
		if errors.As(err, &newer) {
			title = i18n.T("gui.dialog_schema_title")
		}
		return PreflightResult{
			DialogTitle: title,
			DialogBody:  err.Error(),
			Err:         err,
		}
	}
	if requireTools {
		if err := coreapp.CheckPlaybackTools(); err != nil {
			_ = guard.Close()
			return PreflightResult{
				DialogTitle: i18n.T("gui.dialog_tools_title"),
				DialogBody:  err.Error(),
				Err:         err,
			}
		}
	}
	return PreflightResult{Lock: guard}
}

func hasGraphicalDisplay() bool {
	if runtime.GOOS == "windows" {
		return true
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// ShowFatalStartupDialog presents a modal startup error window when a graphical display is available,
// and always writes the error message to errOut.
func ShowFatalStartupDialog(title, body string, errOut io.Writer) {
	if errOut != nil {
		_, _ = fmt.Fprintln(errOut, body)
	}
	if !hasGraphicalDisplay() {
		return
	}
	a := app.NewWithID("com.kasetplayer.kaset-gui")
	a.SetIcon(assets.AppIcon())
	a.Settings().SetTheme(NewTheme("default"))
	w := a.NewWindow(title)
	w.Resize(fyne.NewSize(460, 200))
	w.CenterOnScreen()

	msg := widget.NewLabel(body)
	msg.Wrapping = fyne.TextWrapWord
	okBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_close"), theme.CancelIcon(), func() {
		w.Close()
	})
	okBtn.Importance = widget.HighImportance
	w.SetContent(container.NewPadded(container.NewBorder(
		nil,
		container.NewBorder(nil, nil, nil, okBtn),
		nil,
		nil,
		msg,
	)))
	w.ShowAndRun()
}

// Shell owns the main Fyne window, sidebar navigation, toggleable side panel, and persistent player bar.
type Shell struct {
	fyneApp      fyne.App
	win          fyne.Window
	br           *bridge.Bridge
	ctrl         *bridge.Controller
	svc          *coreapp.Service
	statePath    string
	winState     WindowState
	active       ScreenID
	roomUnread   int
	hintLbl      *widget.Label
	navList      *widget.List
	navOrder     []ScreenID
	screens      map[ScreenID]fyne.CanvasObject
	screenHost   *fyne.Container
	sideTabs     *container.AppTabs
	sideWrapper  *fyne.Container
	playerVM     *playerbar.ViewModel
	playerView   *playerbar.View
	searchVM     *search.ViewModel
	searchView   *search.View
	libraryVM    *guilibrary.ViewModel
	libraryView  *guilibrary.View
	roomsVM      *rooms.ViewModel
	roomsView    *rooms.View
	settingsVM   *settings.ViewModel
	settingsView *settings.View
	sideVM       *sidepanel.ViewModel
	sideView     *sidepanel.View
	onSearchKey  func()
	onQuit       func()
}

// Run launches the Kaset Fyne desktop GUI after running startup guards.
func Run(ctx context.Context, svc *coreapp.Service, errOut io.Writer) int {
	svc.ApplyLanguage()
	coreapp.CleanupOldBinary()

	pre := Preflight(ctx, svc, true)
	if pre.Err != nil {
		ShowFatalStartupDialog(pre.DialogTitle, pre.DialogBody, errOut)
		return 1
	}
	defer func() { _ = pre.Lock.Close() }()

	prefs, _ := svc.Preferences()
	a := app.NewWithID("com.kasetplayer.kaset-gui")
	a.SetIcon(assets.AppIcon())
	a.Settings().SetTheme(NewTheme(prefs.Theme))

	br := bridge.New(ctx, svc, fyne.Do)
	defer br.Close()

	shell := NewShell(a, br, "")
	shell.win.ShowAndRun()
	return 0
}

// NewShell constructs the complete window shell (testable with fyne.io/fyne/v2/test.NewApp()).
func NewShell(a fyne.App, br *bridge.Bridge, statePath string) *Shell {
	svc := br.Service()
	st := LoadWindowState(statePath)
	w := a.NewWindow(i18n.T("gui.window_title"))
	w.SetIcon(assets.AppIcon())
	w.Resize(fyne.NewSize(st.Width, st.Height))

	ctrl := bridge.NewController(br)
	s := &Shell{
		fyneApp:   a,
		win:       w,
		br:        br,
		ctrl:      ctrl,
		svc:       svc,
		statePath: statePath,
		winState:  st,
		active:    st.LastScreen,
		hintLbl:   widget.NewLabel(""),
		navOrder:  []ScreenID{ScreenSearch, ScreenLibrary, ScreenRooms, ScreenSettings},
		screens:   make(map[ScreenID]fyne.CanvasObject),
	}
	s.hintLbl.Truncation = fyne.TextTruncateEllipsis
	s.onQuit = func() {
		if s.roomsVM != nil {
			s.roomsVM.Leave()
		}
		ctrl.StopAll()
	}

	s.playerVM = playerbar.NewViewModel(playerbar.Actions{
		OnPlayPause:     ctrl.TogglePlayPause,
		OnPrev:          ctrl.Previous,
		OnNext:          ctrl.Next,
		OnSeek:          ctrl.SeekTo,
		OnVolume:        ctrl.SetVolume,
		OnToggleVideo:   ctrl.ToggleVideo,
		OnToggleShuffle: ctrl.ToggleShuffle,
		OnCycleRepeat:   ctrl.CycleRepeat,
		OnToggleSide:    s.ToggleSidePanel,
	})
	s.playerView = playerbar.NewView(s.playerVM, br, func(tip string) {
		s.hintLbl.SetText(tip)
	})
	ctrl.Subscribe(func(snap bridge.PlaybackSnapshot) {
		canPlay := len(snap.Queue) > 0 || snap.Playing
		canPrev := len(snap.Queue) > 0 && (snap.RepeatMode == 2 || snap.QueueCursor > 0)
		canNext := len(snap.Queue) > 0 && (snap.RepeatMode == 2 || snap.QueueCursor+1 < len(snap.Queue))
		canSeek := snap.Playing && snap.Duration > 0
		if snap.InRoom {
			canPlay = snap.RoomCanPlay
			canPrev = snap.RoomCanPrev
			canNext = snap.RoomCanNext
			canSeek = snap.RoomCanPlay && snap.Duration > 0
		}
		s.playerVM.Update(playerbar.State{
			TrackID:    snap.Current.ID,
			Title:      snap.Current.Title,
			Artist:     snap.Current.Artist,
			RoomName:   snap.RoomName,
			InRoom:     snap.InRoom,
			Playing:    snap.Playing,
			Paused:     snap.Paused,
			ShowVideo:  snap.ShowVideo,
			Shuffled:   snap.Shuffled,
			RepeatMode: snap.RepeatMode,
			Position:   snap.Position,
			Duration:   snap.Duration,
			Volume:     snap.Volume,
			CanPlay:    canPlay,
			CanPrev:    canPrev,
			CanNext:    canNext,
			CanSeek:    canSeek,
			SideOpen:   s.winState.SideOpen,
		})
	})

	// Toggleable Queue / Lyrics side panel (M3).
	s.sideVM = sidepanel.NewViewModel(br, ctrl)
	s.sideView = sidepanel.NewView(s.sideVM)
	s.sideTabs = s.sideView.Tabs()

	// Search (M2), Library (M3), Rooms (M4), and Settings (M5) screens.
	s.searchVM = search.NewViewModel(br, ctrl)
	s.searchView = search.NewView(s.searchVM, br, w)
	s.onSearchKey = s.searchView.FocusSearch

	s.libraryVM = guilibrary.NewViewModel(br, ctrl)
	s.libraryView = guilibrary.NewView(s.libraryVM, w)

	s.roomsVM = rooms.NewViewModel(br, ctrl, s.sideVM, s.SetRoomUnread, func(rawURL string) {
		if s.roomsView != nil {
			s.roomsView.ShowExternalApprovalDialog(rawURL)
		}
	})
	s.roomsView = rooms.NewView(s.roomsVM, w)
	s.roomsView.SetScreenActive(s.active == ScreenRooms)

	s.settingsVM = settings.NewViewModel(br,
		func(mode string) {
			a.Settings().SetTheme(NewTheme(mode))
		},
		func() {
			if s.libraryVM != nil {
				s.libraryVM.Refresh()
			}
		},
		func(_ string) {
			if s.navList != nil {
				s.navList.Refresh()
			}
		},
	)
	s.settingsVM.SetMaxDownloadsCallback(ctrl.SetMaxDownloads)
	s.settingsView = settings.NewView(s.settingsVM, a, w)
	s.settingsVM.CheckStartupNotice()

	for _, id := range s.navOrder {
		switch id {
		case ScreenSearch:
			s.screens[id] = s.searchView.Object()
		case ScreenLibrary:
			s.screens[id] = s.libraryView.Object()
		case ScreenRooms:
			s.screens[id] = s.roomsView.Object()
		case ScreenSettings:
			s.screens[id] = s.settingsView.Object()
		default:
			s.screens[id] = container.NewCenter(widget.NewLabel(s.screenLabel(id)))
		}
	}
	s.screenHost = container.NewStack(s.screens[s.active])
	s.sideWrapper = container.NewBorder(nil, nil, widget.NewSeparator(), nil,
		container.NewGridWrap(fyne.NewSize(280, 320), s.sideTabs))
	if !st.SideOpen {
		s.sideWrapper.Hide()
	}

	// Sidebar navigation list with unread-chat badge on Rooms.
	s.navList = widget.NewList(
		func() int { return len(s.navOrder) },
		func() fyne.CanvasObject {
			return container.NewHBox(widget.NewIcon(theme.SearchIcon()), widget.NewLabel("Navigation"))
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(s.navOrder) {
				return
			}
			id := s.navOrder[idx]
			box := obj.(*fyne.Container)
			box.Objects[0].(*widget.Icon).SetResource(s.screenIcon(id))
			box.Objects[1].(*widget.Label).SetText(s.screenLabel(id))
		},
	)
	s.navList.OnSelected = func(idx widget.ListItemID) {
		if idx >= 0 && idx < len(s.navOrder) {
			s.SelectScreen(s.navOrder[idx])
		}
	}

	sidebar := container.NewBorder(
		nil,
		container.NewPadded(s.hintLbl),
		nil,
		widget.NewSeparator(),
		container.NewGridWrap(fyne.NewSize(190, 320), s.navList),
	)
	centerAndSide := container.NewBorder(nil, nil, nil, s.sideWrapper, s.screenHost)
	root := container.NewBorder(nil, s.playerView.Object(), sidebar, nil, centerAndSide)
	w.SetContent(root)

	// Select initial remembered screen in sidebar.
	for i, id := range s.navOrder {
		if id == s.active {
			s.navList.Select(i)
			break
		}
	}

	s.registerShortcuts()
	w.SetCloseIntercept(func() {
		s.SaveAndClose()
	})
	return s
}

func (s *Shell) screenIcon(id ScreenID) fyne.Resource {
	switch id {
	case ScreenSearch:
		return theme.SearchIcon()
	case ScreenLibrary:
		return theme.FolderOpenIcon()
	case ScreenRooms:
		return theme.AccountIcon()
	case ScreenSettings:
		return theme.SettingsIcon()
	default:
		return theme.MediaMusicIcon()
	}
}

func (s *Shell) screenLabel(id ScreenID) string {
	switch id {
	case ScreenSearch:
		return i18n.T("gui.nav_search")
	case ScreenLibrary:
		return i18n.T("gui.nav_library")
	case ScreenRooms:
		if s.roomUnread > 0 {
			return i18n.T("gui.nav_rooms_badge", s.roomUnread)
		}
		return i18n.T("gui.nav_rooms")
	case ScreenSettings:
		return i18n.T("gui.nav_settings")
	default:
		return string(id)
	}
}

// Window returns the underlying Fyne window.
func (s *Shell) Window() fyne.Window { return s.win }

// ActiveScreen returns the currently selected sidebar screen ID.
func (s *Shell) ActiveScreen() ScreenID { return s.active }

// PlayerBarVM returns the bottom player bar view model.
func (s *Shell) PlayerBarVM() *playerbar.ViewModel { return s.playerVM }

// SetScreen replaces the content widget for screen id.
func (s *Shell) SetScreen(id ScreenID, content fyne.CanvasObject) {
	s.screens[id] = content
	if s.active == id {
		s.screenHost.Objects = []fyne.CanvasObject{content}
		s.screenHost.Refresh()
	}
}

// SelectScreen switches the main content area to id and records it for persistence.
func (s *Shell) SelectScreen(id ScreenID) {
	content, ok := s.screens[id]
	if !ok {
		return
	}
	s.active = id
	s.winState.LastScreen = id
	s.screenHost.Objects = []fyne.CanvasObject{content}
	s.screenHost.Refresh()
	if s.roomsView != nil {
		s.roomsView.SetScreenActive(id == ScreenRooms)
	}
	if id == ScreenLibrary && s.libraryVM != nil {
		s.libraryVM.Refresh()
	}
	if id == ScreenSettings && s.settingsVM != nil {
		s.settingsVM.Refresh()
	}
}

// SetRoomUnread updates the unread chat badge count on the Rooms sidebar item.
func (s *Shell) SetRoomUnread(unread int) {
	s.roomUnread = max(0, unread)
	if s.navList != nil {
		s.navList.Refresh()
	}
}

// ToggleSidePanel shows or hides the Queue / Lyrics side panel.
func (s *Shell) ToggleSidePanel() {
	s.winState.SideOpen = !s.winState.SideOpen
	if s.winState.SideOpen {
		s.sideWrapper.Show()
	} else {
		s.sideWrapper.Hide()
	}
	cur := s.playerVM.State()
	cur.SideOpen = s.winState.SideOpen
	s.playerVM.Update(cur)
}

func (s *Shell) registerShortcuts() {
	canvas := s.win.Canvas()
	// Ctrl+F -> Search screen
	canvas.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyF, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) {
		for i, id := range s.navOrder {
			if id == ScreenSearch {
				s.navList.Select(i)
				break
			}
		}
		if s.onSearchKey != nil {
			s.onSearchKey()
		}
	})
	// Ctrl+Q -> Quit cleanly
	canvas.AddShortcut(&desktop.CustomShortcut{KeyName: fyne.KeyQ, Modifier: fyne.KeyModifierControl}, func(fyne.Shortcut) {
		s.SaveAndClose()
	})
	// Playback shortcuts (active whenever no input widget holds keyboard focus).
	canvas.SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if canvas.Focused() != nil {
			return
		}
		switch ev.Name {
		case fyne.KeySpace:
			s.playerVM.TriggerPlayPause()
		case fyne.KeyRight:
			s.ctrl.SeekBy(10)
		case fyne.KeyLeft:
			s.ctrl.SeekBy(-10)
		case fyne.KeyUp, fyne.KeyPlus, fyne.KeyEqual:
			s.ctrl.AdjustVolume(5)
		case fyne.KeyDown, fyne.KeyMinus:
			s.ctrl.AdjustVolume(-5)
		case fyne.KeyN:
			s.playerVM.TriggerNext()
		case fyne.KeyP:
			s.playerVM.TriggerPrev()
		case fyne.KeyR:
			s.playerVM.TriggerCycleRepeat()
		case fyne.KeyV:
			s.playerVM.TriggerToggleVideo()
		}
	})
}

// SaveAndClose persists window size and active screen, runs shutdown hooks, and closes the window.
func (s *Shell) SaveAndClose() {
	size := s.win.Canvas().Size()
	if size.Width >= minWindowWidth && size.Height >= minWindowHeight {
		s.winState.Width = size.Width
		s.winState.Height = size.Height
	}
	s.winState.LastScreen = s.active
	_ = SaveWindowState(s.statePath, s.winState)
	if s.onQuit != nil {
		s.onQuit()
	}
	s.win.Close()
}
