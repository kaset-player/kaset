package settings

import (
	"fmt"
	"net/url"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
)

// View renders the Settings screen bound to a ViewModel.
type View struct {
	vm  *ViewModel
	app fyne.App
	win fyne.Window

	langSelect   *widget.Select
	themeSelect  *widget.Select
	musicEntry   *widget.Entry
	serverEntry  *widget.Entry
	cookiesEntry *widget.Entry
	cookiesBadge *widget.Label
	cleanBtn     *widget.Button
	updateLbl    *widget.Label
	checkUpdBtn  *widget.Button
	installBtn   *widget.Button
	aboutLbl     *widget.Label
	statusLbl    *widget.Label

	syncing bool
	root    fyne.CanvasObject
}

// NewView constructs the Settings screen view.
func NewView(vm *ViewModel, a fyne.App, win fyne.Window) *View {
	v := &View{
		vm:           vm,
		app:          a,
		win:          win,
		musicEntry:   widget.NewEntry(),
		serverEntry:  widget.NewEntry(),
		cookiesEntry: widget.NewEntry(),
		cookiesBadge: widget.NewLabel(i18n.T("gui.settings_cookies_disconnected")),
		updateLbl:    widget.NewLabel(""),
		aboutLbl:     widget.NewLabel(""),
		statusLbl:    widget.NewLabel(""),
	}
	v.cookiesEntry.SetPlaceHolder(i18n.T("gui.settings_cookies_placeholder"))
	v.updateLbl.Wrapping = fyne.TextWrapWord
	v.aboutLbl.Wrapping = fyne.TextWrapWord
	v.statusLbl.Wrapping = fyne.TextWrapWord

	langOptions := []string{
		i18n.T("gui.settings_lang_auto"),
		"English (en)",
		"Türkçe (tr)",
	}
	v.langSelect = widget.NewSelect(langOptions, func(choice string) {
		if v.syncing {
			return
		}
		switch choice {
		case "English (en)":
			v.vm.SaveLanguage("en")
		case "Türkçe (tr)":
			v.vm.SaveLanguage("tr")
		default:
			v.vm.SaveLanguage("auto")
		}
	})

	themeOptions := []string{
		i18n.T("gui.settings_theme_system"),
		i18n.T("gui.settings_theme_dark"),
		i18n.T("gui.settings_theme_light"),
	}
	v.themeSelect = widget.NewSelect(themeOptions, func(choice string) {
		if v.syncing {
			return
		}
		switch choice {
		case i18n.T("gui.settings_theme_dark"):
			v.vm.SaveTheme("dark")
		case i18n.T("gui.settings_theme_light"):
			v.vm.SaveTheme("light")
		default:
			v.vm.SaveTheme("default")
		}
	})

	saveMusicBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_save"), theme.DocumentSaveIcon(), func() {
		v.vm.SaveMusicDir(v.musicEntry.Text)
	})
	saveServerBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_save"), theme.DocumentSaveIcon(), func() {
		v.vm.SaveDefaultServer(v.serverEntry.Text)
	})
	saveCookiesBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_save"), theme.DocumentSaveIcon(), func() {
		v.vm.SaveBrowserCookies(v.cookiesEntry.Text)
	})

	v.cleanBtn = widget.NewButtonWithIcon(i18n.T("gui.settings_clean_preview"), theme.DeleteIcon(), func() {
		v.vm.ScanOrphans(func(orphans []library.Orphan) {
			if len(orphans) == 0 || v.win == nil {
				return
			}
			dialog.ShowConfirm(
				i18n.T("gui.settings_clean_orphans"),
				i18n.T("gui.settings_clean_confirm", len(orphans)),
				func(ok bool) {
					if ok {
						v.vm.ConfirmCleanOrphans()
					}
				},
				v.win,
			)
		})
	})

	v.checkUpdBtn = widget.NewButtonWithIcon(i18n.T("gui.settings_update_check"), theme.ViewRefreshIcon(), func() {
		v.vm.CheckForUpdates()
	})
	openRelBtn := widget.NewButtonWithIcon(i18n.T("gui.settings_update_open_releases"), theme.InfoIcon(), func() {
		if v.app != nil {
			if u, err := url.Parse(ReleasesURL); err == nil {
				_ = v.app.OpenURL(u)
			}
		}
	})
	v.installBtn = widget.NewButtonWithIcon(i18n.T("gui.settings_update_install"), theme.DownloadIcon(), func() {
		v.vm.ApplyUpdate()
	})
	v.installBtn.Importance = widget.HighImportance
	v.installBtn.Disable()

	form := container.NewVBox(
		widget.NewLabelWithStyle(i18n.T("gui.nav_settings"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewSeparator(),

		widget.NewForm(
			widget.NewFormItem(i18n.T("gui.settings_language"), v.langSelect),
			widget.NewFormItem(i18n.T("gui.settings_theme"), v.themeSelect),
			widget.NewFormItem(i18n.T("gui.settings_music_dir"), container.NewBorder(nil, nil, nil, saveMusicBtn, v.musicEntry)),
			widget.NewFormItem(i18n.T("gui.settings_default_server"), container.NewBorder(nil, nil, nil, saveServerBtn, v.serverEntry)),
			widget.NewFormItem(i18n.T("gui.settings_cookies"), container.NewVBox(
				container.NewBorder(nil, nil, nil, saveCookiesBtn, v.cookiesEntry),
				v.cookiesBadge,
			)),
		),

		widget.NewSeparator(),
		widget.NewLabelWithStyle(i18n.T("gui.settings_clean_orphans"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(v.cleanBtn),

		widget.NewSeparator(),
		widget.NewLabelWithStyle(i18n.T("gui.settings_updates"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		v.updateLbl,
		container.NewHBox(v.checkUpdBtn, openRelBtn, v.installBtn),

		widget.NewSeparator(),
		widget.NewLabelWithStyle(i18n.T("gui.settings_about"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		v.aboutLbl,
		widget.NewSeparator(),
		v.statusLbl,
	)

	v.root = container.NewVScroll(container.NewPadded(form))
	vm.Subscribe(v.render)
	vm.Refresh()
	return v
}

// Object returns the root canvas object for the Settings screen.
func (v *View) Object() fyne.CanvasObject { return v.root }

func (v *View) render(st State) {
	v.syncing = true
	defer func() { v.syncing = false }()

	switch st.Language {
	case "en":
		v.langSelect.SetSelected("English (en)")
	case "tr":
		v.langSelect.SetSelected("Türkçe (tr)")
	default:
		v.langSelect.SetSelected(i18n.T("gui.settings_lang_auto"))
	}

	switch st.Theme {
	case "dark":
		v.themeSelect.SetSelected(i18n.T("gui.settings_theme_dark"))
	case "light":
		v.themeSelect.SetSelected(i18n.T("gui.settings_theme_light"))
	default:
		v.themeSelect.SetSelected(i18n.T("gui.settings_theme_system"))
	}

	if v.musicEntry.Text == "" && st.MusicDir != "" {
		v.musicEntry.SetText(st.MusicDir)
	}
	if v.serverEntry.Text == "" && st.DefaultServer != "" {
		v.serverEntry.SetText(st.DefaultServer)
	}
	if v.cookiesEntry.Text == "" && st.CookiesFromBrowser != "" {
		v.cookiesEntry.SetText(st.CookiesFromBrowser)
	}

	if st.CookiesConnected {
		v.cookiesBadge.SetText(i18n.T("gui.settings_cookies_connected", st.CookiesFromBrowser))
	} else {
		v.cookiesBadge.SetText(i18n.T("gui.settings_cookies_disconnected"))
	}

	if st.ScanningOrphan {
		v.cleanBtn.Disable()
	} else {
		v.cleanBtn.Enable()
	}

	v.updateLbl.SetText(st.UpdateStatus)
	if st.UpdateChecking || st.UpdateApplying {
		v.checkUpdBtn.Disable()
	} else {
		v.checkUpdBtn.Enable()
	}
	if st.UpdateAvailable && !st.UpdateApplying {
		v.installBtn.Enable()
	} else {
		v.installBtn.Disable()
	}

	if st.About.Version != "" {
		v.aboutLbl.SetText(i18n.T(
			"gui.settings_about_text",
			fmt.Sprintf("%s (%s)", st.About.Version, st.About.Frontend),
			st.About.SchemaVersion,
			st.About.DataDir,
			st.About.ConfigPath,
		))
	}
	v.statusLbl.SetText(st.Status)
}
