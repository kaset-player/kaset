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
	AudioFormat        string
	Equalizer          string
	MaxDownloads       int
	RoomChatOverlay    bool
	ShareLocalHash     bool
	UpdateMode         string
	MusicDir           string
	DefaultServer      string
	CookiesFromBrowser string
	CookiesConnected   bool
	TrustedLinks       []string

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
	onMaxDLChanged   func(n int)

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
			Language:        "auto",
			Theme:           "default",
			AudioFormat:     "opus",
			Equalizer:       "flat",
			MaxDownloads:    2,
			RoomChatOverlay: true,
			ShareLocalHash:  true,
			UpdateMode:      "notify",
			UpdateStatus:    i18n.T("gui.settings_update_up_to_date", version.Number),
		},
	}
}

// SetMaxDownloadsCallback registers an optional callback invoked when max_parallel_downloads changes.
func (vm *ViewModel) SetMaxDownloadsCallback(fn func(int)) {
	vm.mu.Lock()
	vm.onMaxDLChanged = fn
	vm.mu.Unlock()
}

// State returns a snapshot of the Settings screen state.
func (vm *ViewModel) State() State {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	s := vm.state
	s.TrustedLinks = slices.Clone(vm.state.TrustedLinks)
	return s
}

// Subscribe registers fn for Settings state updates on the UI thread.
func (vm *ViewModel) Subscribe(fn func(State)) {
	if fn == nil {
		return
	}
	vm.mu.Lock()
	vm.listeners = append(vm.listeners, fn)
	cur := vm.state
	cur.TrustedLinks = slices.Clone(vm.state.TrustedLinks)
	vm.mu.Unlock()
	fn(cur)
}

func (vm *ViewModel) emit() {
	vm.mu.Lock()
	snap := vm.state
	snap.TrustedLinks = slices.Clone(vm.state.TrustedLinks)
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
		trusted, trustedErr := svc.TrustedExternalMedia()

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
			audioFmt := prefs.AudioFormat
			if audioFmt == "" {
				audioFmt = "opus"
			}
			eq := prefs.Equalizer
			if eq == "" {
				eq = "flat"
			}
			updateMode := prefs.UpdateMode
			if updateMode == "" {
				updateMode = "notify"
			}
			maxDL := prefs.MaxDownloads
			if maxDL < 1 {
				maxDL = 2
			}
			vm.state.Language = lang
			vm.state.Theme = themeMode
			vm.state.AudioFormat = audioFmt
			vm.state.Equalizer = eq
			vm.state.MaxDownloads = maxDL
			vm.state.RoomChatOverlay = prefs.RoomChatOverlay
			vm.state.ShareLocalHash = prefs.ShareLocalHash
			vm.state.UpdateMode = updateMode
			vm.state.MusicDir = prefs.MusicDir
			vm.state.DefaultServer = prefs.DefaultServer
			vm.state.CookiesFromBrowser = prefs.CookiesFromBrowser
			vm.state.CookiesConnected = prefs.BrowserCookies
		}
		if aboutErr == nil {
			vm.state.About = about
		}
		if trustedErr == nil {
			vm.state.TrustedLinks = trusted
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

// SaveUpdateMode persists update.mode ("notify" or "off") to config.toml.
func (vm *ViewModel) SaveUpdateMode(mode string) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "off" {
		mode = "notify"
	}
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveUpdateMode(mode); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.UpdateMode = mode
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveAudioFormat persists audio_format ("opus", "m4a", "mp3") to config.toml.
func (vm *ViewModel) SaveAudioFormat(format string) {
	format = strings.ToLower(strings.TrimSpace(format))
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveAudioFormat(format); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.AudioFormat = format
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveEqualizer persists player.equalizer ("flat", "bass", "vocal", "treble") to config.toml.
func (vm *ViewModel) SaveEqualizer(eq string) {
	eq = strings.ToLower(strings.TrimSpace(eq))
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveEqualizer(eq); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.Equalizer = eq
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveMaxDownloads persists max_parallel_downloads to config.toml.
func (vm *ViewModel) SaveMaxDownloads(n int) {
	if n < 1 {
		n = 1
	}
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveMaxParallelDownloads(n); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.MaxDownloads = n
		vm.state.Status = i18n.T("gui.settings_saved")
		cb := vm.onMaxDLChanged
		vm.mu.Unlock()
		vm.emit()
		if cb != nil {
			cb(n)
		}
	})
}

// SaveRoomChatOverlay persists player.room_chat_overlay to config.toml.
func (vm *ViewModel) SaveRoomChatOverlay(enabled bool) {
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveRoomChatOverlay(enabled); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.RoomChatOverlay = enabled
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
	})
}

// SaveShareLocalHash persists local_media.share_hash to config.toml.
func (vm *ViewModel) SaveShareLocalHash(enabled bool) {
	vm.br.Go(func(_ context.Context) {
		if err := vm.br.Service().SaveShareLocalHash(enabled); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.mu.Lock()
		vm.state.ShareLocalHash = enabled
		vm.state.Status = i18n.T("gui.settings_saved")
		vm.mu.Unlock()
		vm.emit()
	})
}

// AddTrustedLink validates and adds rawURL to trusted_media.json.
func (vm *ViewModel) AddTrustedLink(rawURL string) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().TrustExternalMedia(ctx, rawURL); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.reloadTrustedLockedStatus(i18n.T("gui.settings_saved"))
	})
}

// UpdateTrustedLink validates newURL and replaces oldURL in trusted_media.json.
func (vm *ViewModel) UpdateTrustedLink(oldURL, newURL string) {
	newURL = strings.TrimSpace(newURL)
	if newURL == "" {
		return
	}
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().UpdateTrustedExternalMedia(ctx, oldURL, newURL); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.reloadTrustedLockedStatus(i18n.T("gui.settings_saved"))
	})
}

// RemoveTrustedLink deletes rawURL from trusted_media.json.
func (vm *ViewModel) RemoveTrustedLink(rawURL string) {
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().UntrustExternalMedia(ctx, rawURL); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.reloadTrustedLockedStatus(i18n.T("gui.settings_saved"))
	})
}

// ClearTrustedLinks deletes all trusted external links from trusted_media.json.
func (vm *ViewModel) ClearTrustedLinks() {
	vm.br.Go(func(ctx context.Context) {
		if err := vm.br.Service().ClearTrustedExternalMedia(ctx); err != nil {
			vm.setStatus(err.Error())
			return
		}
		vm.reloadTrustedLockedStatus(i18n.T("gui.settings_saved"))
	})
}

func (vm *ViewModel) reloadTrustedLockedStatus(status string) {
	list, err := vm.br.Service().TrustedExternalMedia()
	vm.mu.Lock()
	if err != nil {
		vm.state.Status = err.Error()
	} else {
		vm.state.TrustedLinks = list
		vm.state.Status = status
	}
	vm.mu.Unlock()
	vm.emit()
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
