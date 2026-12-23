// Package settings implements the Settings screen view model and Fyne view
// covering language, theme, download directory, default room server, browser cookies,
// orphan cleanup, update status/actions, and About metadata.
package settings

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/version"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

// ReleasesURL is the official GitHub releases page for Kaset.
const ReleasesURL = "https://github.com/kaset-player/kaset/releases"

// State holds the observable Settings screen state.
type State struct {
	Language           string
	Theme              string
	MusicDir           string
	DefaultServer      string
	CookiesFromBrowser string
	CookiesConnected   bool

	OrphanCount    int
	ScanningOrphan bool

	UpdateChecking  bool
	UpdateApplying  bool
	UpdateAvailable bool
	UpdateVersion   string
	UpdateSeverity  string
	UpdateStatus    string
	UpdateBanner    string

	About  app.AboutInfo
	Status string
}

// ViewModel manages Settings persistence, orphan cleanup, and update checks off the UI thread.
type ViewModel struct {
	br               *bridge.Bridge
	onThemeChanged   func(mode string)
	onCookiesChanged func()
	onLangChanged    func(lang string)

	mu        sync.Mutex
	state     State
	listeners []func(State)
}

// NewViewModel creates a Settings ViewModel backed by br.
func NewViewModel(
	br *bridge.Bridge,
	onThemeChanged func(mode string),
	onCookiesChanged func(),
	onLangChanged func(lang string),
) *ViewModel {
	return &ViewModel{
		br:               br,
		onThemeChanged:   onThemeChanged,
		onCookiesChanged: onCookiesChanged,
		onLangChanged:    onLangChanged,
		state: State{
			Language:     "auto",
			Theme:        "default",
			UpdateStatus: i18n.T("gui.settings_update_up_to_date", version.Number),
		},
	}
}

// State returns a snapshot of the Settings screen state.
func (vm *ViewModel) State() State {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	return vm.state
}

// Subscribe registers fn for Settings state updates on the UI thread.
func (vm *ViewModel) Subscribe(fn func(State)) {
	if fn == nil {
		return
	}
	vm.mu.Lock()
	vm.listeners = append(vm.listeners, fn)
	cur := vm.state
	vm.mu.Unlock()
	fn(cur)
}

func (vm *ViewModel) emit() {
	vm.mu.Lock()
	snap := vm.state
	subs := slices.Clone(vm.listeners)
	vm.mu.Unlock()
	vm.br.UI(func() {
		for _, fn := range subs {
			fn(snap)
		}
	})
}

// Refresh loads current preferences and About metadata from core.
func (vm *ViewModel) Refresh() {
	if vm.br == nil || vm.br.Service() == nil {
		return
	}
	vm.br.Go(func(_ context.Context) {
		svc := vm.br.Service()
		prefs, err := svc.Preferences()
		about, aboutErr := svc.About()

		vm.mu.Lock()
		if err != nil {
			vm.state.Status = err.Error()
		} else {
			lang := prefs.Language
			if lang == "" {
				lang = "auto"
			}
			themeMode := prefs.Theme
			if themeMode == "" {
				themeMode = "default"
			}
			vm.state.Language = lang
			vm.state.Theme = themeMode
			vm.state.MusicDir = prefs.MusicDir
			vm.state.DefaultServer = prefs.DefaultServer
			vm.state.CookiesFromBrowser = prefs.CookiesFromBrowser
			vm.state.CookiesConnected = prefs.BrowserCookies
		}
		if aboutErr == nil {
			vm.state.About = about
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// CheckStartupNotice runs a non-intrusive background update check respecting the shared 12-hour window.
func (vm *ViewModel) CheckStartupNotice() {
	if vm.br == nil || vm.br.Service() == nil {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		notice, ok := vm.br.Service().CheckUpdateNotice(ctx)
		if !ok {
			return
		}
		vm.mu.Lock()
		vm.state.UpdateAvailable = true
		vm.state.UpdateVersion = notice.Version
		if notice.Critical {
			vm.state.UpdateSeverity = "critical"
		} else {
			vm.state.UpdateSeverity = "recommended"
		}
		vm.state.UpdateBanner = notice.Text
		vm.state.UpdateStatus = i18n.T("gui.settings_update_available", notice.Version, vm.state.UpdateSeverity)
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveLanguage persists ui.language ("auto", "en", "tr") and applies i18n immediately.
func (vm *ViewModel) SaveLanguage(lang string) {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		lang = "auto"
	}
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveLanguage(lang); err != nil {
			vm.setStatus(err.Error())
			return
		}
		i18n.Set(lang)
		vm.mu.Lock()
		vm.state.Language = lang
		vm.state.Status = i18n.T("gui.settings_lang_restart_hint")
		vm.mu.Unlock()
		vm.emit()
		if vm.onLangChanged != nil {
			vm.br.UI(func() { vm.onLangChanged(lang) })
		}
	})
}

// SaveTheme persists ui.theme ("default", "dark", "light") and applies it live.
func (vm *ViewModel) SaveTheme(mode string) {
	mode = strings.TrimSpace(mode)
	if mode == "" {
		mode = "default"
	}
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveTheme(mode); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.Theme = mode
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
		if vm.onThemeChanged != nil {
			vm.br.UI(func() { vm.onThemeChanged(mode) })
		}
	})
}

// SaveMusicDir persists the download directory to config.toml.
func (vm *ViewModel) SaveMusicDir(dir string) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return
	}
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveMusicDir(dir); err != nil {
			vm.setStatus(err.Error())
			return
		}
		about, _ := vm.br.Service().About()
		vm.mu.Lock()
		vm.state.MusicDir = dir
		vm.state.About = about
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveDefaultServer validates and promotes rawURL as the default room server.
func (vm *ViewModel) SaveDefaultServer(rawURL string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().SetDefaultRoomServer(ctx, rawURL); err != nil {
			vm.setStatus(err.Error())
			return
		}
		prefs, _ := vm.br.Service().Preferences()
		vm.mu.Lock()
		vm.state.DefaultServer = prefs.DefaultServer
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveBrowserCookies persists youtube.cookies_from_browser (empty disables) and notifies Library.
func (vm *ViewModel) SaveBrowserCookies(browser string) {
	browser = strings.TrimSpace(browser)
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveBrowserCookies(browser); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.CookiesFromBrowser = browser
		vm.state.CookiesConnected = browser != ""
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
		if vm.onCookiesChanged != nil {
			vm.onCookiesChanged()
		}
	})
}

// ScanOrphans inspects orphan downloads without deleting any files and invokes onResult on the UI thread.
func (vm *ViewModel) ScanOrphans(onResult func(orphans []library.Orphan)) {
	vm.mu.Lock()
	vm.state.ScanningOrphan = true
	vm.mu.Unlock()
	vm.emit()

	vm.br.Go(func(ctx context.Context) {
		orphans, err := vm.br.Service().Clean(ctx, false)
		vm.mu.Lock()
		vm.state.ScanningOrphan = false
		if err != nil {
			vm.state.Status = err.Error()
		} else {
			vm.state.OrphanCount = len(orphans)
			if len(orphans) == 0 {
				vm.state.Status = i18n.T("gui.settings_clean_none")
			}
		}
		vm.mu.Unlock()
		vm.emit()
		if err == nil && onResult != nil {
			vm.br.UI(func() { onResult(orphans) })
		}
	})
}

// ConfirmCleanOrphans deletes confirmed orphan downloads inside music_dir.
func (vm *ViewModel) ConfirmCleanOrphans() {
	vm.br.Go(func(ctx context.Context) {
		removed, err := vm.br.Service().Clean(ctx, true)
		vm.mu.Lock()
		if err != nil {
			vm.state.Status = err.Error()
		} else {
			vm.state.OrphanCount = 0
			vm.state.Status = i18n.T("gui.settings_clean_done", len(removed))
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// CheckForUpdates runs a forced update check for kaset-gui.
func (vm *ViewModel) CheckForUpdates() {
	vm.mu.Lock()
	vm.state.UpdateChecking = true
	vm.mu.Unlock()
	vm.emit()

	vm.br.Go(func(ctx context.Context) {
		res, err := vm.br.Service().CheckUpdate(ctx, true)
		vm.mu.Lock()
		vm.state.UpdateChecking = false
		if err != nil {
			vm.state.UpdateStatus = err.Error()
		} else if res.Available && res.Manifest != nil {
			vm.state.UpdateAvailable = true
			vm.state.UpdateVersion = res.Manifest.Version
			vm.state.UpdateSeverity = res.Manifest.Severity
			vm.state.UpdateStatus = i18n.T("gui.settings_update_available", res.Manifest.Version, res.Manifest.Severity)
		} else {
			vm.state.UpdateAvailable = false
			vm.state.UpdateVersion = ""
			vm.state.UpdateSeverity = ""
			vm.state.UpdateStatus = i18n.T("gui.settings_update_up_to_date", version.Number)
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

// ApplyUpdate downloads, verifies, and installs the signed kaset-gui update when triggered by the user.
func (vm *ViewModel) ApplyUpdate() {
	vm.mu.Lock()
	if vm.state.UpdateApplying {
		vm.mu.Unlock()
		return
	}
	vm.state.UpdateApplying = true
	vm.mu.Unlock()
	vm.emit()

	vm.br.Go(func(ctx context.Context) {
		var buf bytes.Buffer
		err := vm.br.Service().ApplyFrontendUpdate(ctx, &buf)
		vm.mu.Lock()
		vm.state.UpdateApplying = false
		if err != nil {
			vm.state.UpdateStatus = err.Error()
		} else if msg := strings.TrimSpace(buf.String()); msg != "" {
			vm.state.UpdateStatus = msg
		}
		vm.mu.Unlock()
		vm.emit()
	})
}

func (vm *ViewModel) setStatus(msg string) {
	vm.mu.Lock()
	vm.state.Status = msg
	vm.mu.Unlock()
	vm.emit()
}
