package settings

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/update"
	"github.com/kaset-player/kaset/internal/core/youtube"
	"github.com/kaset-player/kaset/internal/gui/bridge"
)

func TestSettingsPersistCookiesLanguageThemeDirServerAndTRCatalog(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))

	a := test.NewApp()
	defer a.Quit()

	svc := app.NewForFrontend(youtube.New(nil), app.FrontendGUI)
	uiQueue := make(chan func(), 128)
	br := bridge.New(context.Background(), svc, func(fn func()) {
		select {
		case uiQueue <- fn:
		default:
		}
	})
	defer br.Close()

	drainUI := func() {
		for {
			select {
			case fn := <-uiQueue:
				fn()
			default:
				return
			}
		}
	}

	var appliedTheme, appliedLang string
	cookiesNotified := false
	vm := NewViewModel(br,
		func(mode string) { appliedTheme = mode },
		func() { cookiesNotified = true },
		func(lang string) { appliedLang = lang },
	)

	w := a.NewWindow("Settings")
	v := NewView(vm, a, w)
	w.SetContent(v.Object())
	drainUI()

	vm.SaveTheme("dark")
	vm.SaveLanguage("tr")
	vm.SaveBrowserCookies("firefox")
	vm.SaveUpdateMode("off")
	vm.SaveAudioFormat("mp3")
	vm.SaveEqualizer("bass")
	vm.SaveMaxDownloads(4)
	vm.SaveRoomChatOverlay(false)
	vm.SaveShareLocalHash(false)
	musicDir := filepath.Join(tmp, "downloads")
	vm.SaveMusicDir(musicDir)
	vm.SaveDefaultServer("https://rooms.example.com")

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		drainUI()
		st := vm.State()
		if st.Theme == "dark" && appliedTheme == "dark" &&
			st.Language == "tr" && appliedLang == "tr" &&
			st.CookiesConnected && cookiesNotified &&
			st.UpdateMode == "off" &&
			st.AudioFormat == "mp3" &&
			st.Equalizer == "bass" &&
			st.MaxDownloads == 4 &&
			!st.RoomChatOverlay &&
			!st.ShareLocalHash &&
			st.MusicDir == musicDir &&
			st.DefaultServer == "https://rooms.example.com" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	drainUI()

	st := vm.State()
	if st.Theme != "dark" || appliedTheme != "dark" {
		t.Fatalf("expected dark theme persisted and applied, got st=%q cb=%q", st.Theme, appliedTheme)
	}
	if st.UpdateMode != "off" || st.AudioFormat != "mp3" || st.Equalizer != "bass" ||
		st.MaxDownloads != 4 || st.RoomChatOverlay || st.ShareLocalHash {
		t.Fatalf("expected extended settings persisted, got %+v", st)
	}
	if st.Language != "tr" || appliedLang != "tr" {
		t.Fatalf("expected tr language persisted and applied, got st=%q cb=%q", st.Language, appliedLang)
	}
	if !st.CookiesConnected || st.CookiesFromBrowser != "firefox" || !cookiesNotified {
		t.Fatalf("expected firefox cookies connected and notified, got %+v notified=%v", st, cookiesNotified)
	}
	if st.MusicDir != musicDir {
		t.Fatalf("expected music_dir %q, got %q", musicDir, st.MusicDir)
	}
	if st.DefaultServer != "https://rooms.example.com" {
		t.Fatalf("expected default server https://rooms.example.com, got %q", st.DefaultServer)
	}

	// Verify TR strings render cleanly on main screens without raw key leakage.
	for _, key := range []string{
		"gui.nav_search",
		"gui.nav_library",
		"gui.nav_rooms",
		"gui.nav_settings",
		"gui.settings_language",
		"gui.settings_cookies",
		"gui.settings_updates",
		"gui.settings_about",
	} {
		got := i18n.T(key)
		if got == "" || got == key || strings.HasPrefix(got, "gui.") {
			t.Fatalf("expected Turkish translation for %q, got %q", key, got)
		}
	}
}

func TestShared12HourUpdateNoticeAcrossFrontends(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))

	paths, err := config.ResolvePaths()
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(filepath.Dir(paths.Log), "update_state.json")
	now := time.Now().UTC()
	if err := update.SaveState(statePath, update.CheckState{
		CheckedAt:  now,
		NotifiedAt: now,
		Manifest: &update.Manifest{
			Version:   "9.9.9",
			Severity:  "recommended",
			ExpiresAt: now.Add(24 * time.Hour),
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Because TUI/previous check already notified within the last 12h, GUI must NOT re-notify.
	guiSvc := app.NewForFrontend(youtube.New(nil), app.FrontendGUI)
	if _, notify := guiSvc.CheckUpdateNotice(context.Background()); notify {
		t.Fatal("expected shared 12h update_state.json to suppress duplicate notice across frontends")
	}
}

func TestSettingsTrustedLinksAddEditRemoveClearAndValidation(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })

	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "cfg"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(tmp, "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))

	svc := app.NewForFrontend(youtube.New(nil), app.FrontendGUI)
	br := bridge.New(context.Background(), svc, func(fn func()) { fn() })
	defer br.Close()
	vm := NewViewModel(br, nil, nil, nil)

	waitUntil := func(cond func(State) bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if cond(vm.State()) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("condition timed out; state=%+v", vm.State())
	}

	// Reject non-http(s) URL.
	vm.AddTrustedLink("file:///etc/passwd")
	waitUntil(func(st State) bool { return st.Status != "" })
	if len(vm.State().TrustedLinks) != 0 {
		t.Fatalf("expected file:// link rejected, got %v", vm.State().TrustedLinks)
	}

	// Add two valid links.
	vm.AddTrustedLink("https://vimeo.com/111")
	waitUntil(func(st State) bool { return len(st.TrustedLinks) == 1 })
	vm.AddTrustedLink("https://soundcloud.com/artist/track")
	waitUntil(func(st State) bool { return len(st.TrustedLinks) == 2 })

	// Edit first link.
	vm.UpdateTrustedLink("https://vimeo.com/111", "https://vimeo.com/222")
	waitUntil(func(st State) bool {
		return len(st.TrustedLinks) == 2 && st.TrustedLinks[0] == "https://vimeo.com/222"
	})

	// Remove second link.
	vm.RemoveTrustedLink("https://soundcloud.com/artist/track")
	waitUntil(func(st State) bool {
		return len(st.TrustedLinks) == 1 && st.TrustedLinks[0] == "https://vimeo.com/222"
	})

	// Clear all links.
	vm.ClearTrustedLinks()
	waitUntil(func(st State) bool { return len(st.TrustedLinks) == 0 })
}
