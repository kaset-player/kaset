package settings

import (
	"fmt"
	"net/url"
	"strconv"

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

	langSelect       *widget.Select
	themeSelect      *widget.Select
	audioFmtSelect   *widget.Select
	eqSelect         *widget.Select
	maxDLSelect      *widget.Select
	updateModeSelect *widget.Select
	chatOverlayCheck *widget.Check
	shareHashCheck   *widget.Check
	musicEntry       *widget.Entry
	serverEntry      *widget.Entry
	cookiesEntry     *widget.Entry
	cookiesBadge     *widget.Label
	trustedEntry     *widget.Entry
	trustedBox       *fyne.Container
	trustedClearBtn  *widget.Button
	trustedLinks     []string
	cleanBtn         *widget.Button
	updateLbl        *widget.Label
	checkUpdBtn      *widget.Button
	installBtn       *widget.Button
	aboutLbl         *widget.Label
	statusLbl        *widget.Label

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
		trustedEntry: widget.NewEntry(),
		trustedBox:   container.NewVBox(),
		updateLbl:    widget.NewLabel(""),
		aboutLbl:     widget.NewLabel(""),
		statusLbl:    widget.NewLabel(""),
	}
	v.cookiesEntry.SetPlaceHolder(i18n.T("gui.settings_cookies_placeholder"))
	v.trustedEntry.SetPlaceHolder(i18n.T("gui.settings_trusted_placeholder"))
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
		i18n.T("gui.settings_theme_hc"),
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
		case i18n.T("gui.settings_theme_hc"):
			v.vm.SaveTheme("high-contrast")
		default:
			v.vm.SaveTheme("default")
		}
	})

	v.audioFmtSelect = widget.NewSelect([]string{"opus", "m4a", "mp3"}, func(choice string) {
		if v.syncing || choice == "" {
			return
		}
		v.vm.SaveAudioFormat(choice)
	})

	eqOptions := []string{
		i18n.T("gui.settings_eq_flat"),
		i18n.T("gui.settings_eq_bass"),
		i18n.T("gui.settings_eq_vocal"),
		i18n.T("gui.settings_eq_treble"),
	}
	v.eqSelect = widget.NewSelect(eqOptions, func(choice string) {
		if v.syncing {
			return
		}
		switch choice {
		case i18n.T("gui.settings_eq_bass"):
			v.vm.SaveEqualizer("bass")
		case i18n.T("gui.settings_eq_vocal"):
			v.vm.SaveEqualizer("vocal")
		case i18n.T("gui.settings_eq_treble"):
			v.vm.SaveEqualizer("treble")
		default:
			v.vm.SaveEqualizer("flat")
		}
	})

	v.maxDLSelect = widget.NewSelect([]string{"1", "2", "3", "4", "6"}, func(choice string) {
		if v.syncing {
			return
		}
		if n, err := strconv.Atoi(choice); err == nil {
			v.vm.SaveMaxDownloads(n)
		}
	})

	v.chatOverlayCheck = widget.NewCheck(i18n.T("gui.settings_room_chat_overlay"), func(checked bool) {
		if v.syncing {
			return
		}
		v.vm.SaveRoomChatOverlay(checked)
	})
	v.shareHashCheck = widget.NewCheck(i18n.T("gui.settings_share_local_hash"), func(checked bool) {
		if v.syncing {
			return
		}
		v.vm.SaveShareLocalHash(checked)
	})

	updateModeOptions := []string{
		i18n.T("gui.settings_update_mode_notify"),
		i18n.T("gui.settings_update_mode_off"),
	}
	v.updateModeSelect = widget.NewSelect(updateModeOptions, func(choice string) {
		if v.syncing {
			return
		}
		if choice == i18n.T("gui.settings_update_mode_off") {
			v.vm.SaveUpdateMode("off")
		} else {
			v.vm.SaveUpdateMode("notify")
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

	addTrustedBtn := widget.NewButtonWithIcon(i18n.T("gui.settings_trusted_add"), theme.ContentAddIcon(), func() {
		v.vm.AddTrustedLink(v.trustedEntry.Text)
		v.trustedEntry.SetText("")
	})
	v.trustedClearBtn = widget.NewButtonWithIcon(i18n.T("gui.btn_clear"), theme.DeleteIcon(), func() {
		count := len(v.trustedLinks)
		if count == 0 || v.win == nil {
			return
		}
		dialog.ShowConfirm(
			i18n.T("gui.settings_trusted_links"),
			i18n.T("gui.settings_trusted_clear_confirm", count),
			func(ok bool) {
				if ok {
					v.vm.ClearTrustedLinks()
				}
			},
			v.win,
		)
	})
	v.trustedClearBtn.Disable()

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
			widget.NewFormItem(i18n.T("gui.settings_audio_format"), v.audioFmtSelect),
			widget.NewFormItem(i18n.T("gui.settings_equalizer"), v.eqSelect),
			widget.NewFormItem(i18n.T("gui.settings_max_downloads"), v.maxDLSelect),
			widget.NewFormItem(i18n.T("gui.settings_music_dir"), container.NewBorder(nil, nil, nil, saveMusicBtn, v.musicEntry)),
			widget.NewFormItem(i18n.T("gui.settings_default_server"), container.NewBorder(nil, nil, nil, saveServerBtn, v.serverEntry)),
			widget.NewFormItem(i18n.T("gui.settings_cookies"), container.NewVBox(
				container.NewBorder(nil, nil, nil, saveCookiesBtn, v.cookiesEntry),
				v.cookiesBadge,
			)),
		),
		v.chatOverlayCheck,
		v.shareHashCheck,

		widget.NewSeparator(),
		widget.NewLabelWithStyle(i18n.T("gui.settings_trusted_links"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewBorder(nil, nil, nil, container.NewHBox(addTrustedBtn, v.trustedClearBtn), v.trustedEntry),
		v.trustedBox,

		widget.NewSeparator(),
		widget.NewLabelWithStyle(i18n.T("gui.settings_clean_orphans"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(v.cleanBtn),

		widget.NewSeparator(),
		widget.NewLabelWithStyle(i18n.T("gui.settings_updates"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewForm(
			widget.NewFormItem(i18n.T("gui.settings_update_mode"), v.updateModeSelect),
		),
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
	case "high-contrast":
		v.themeSelect.SetSelected(i18n.T("gui.settings_theme_hc"))
	default:
		v.themeSelect.SetSelected(i18n.T("gui.settings_theme_system"))
	}

	if st.AudioFormat != "" {
		v.audioFmtSelect.SetSelected(st.AudioFormat)
	}
	switch st.Equalizer {
	case "bass":
		v.eqSelect.SetSelected(i18n.T("gui.settings_eq_bass"))
	case "vocal":
		v.eqSelect.SetSelected(i18n.T("gui.settings_eq_vocal"))
	case "treble":
		v.eqSelect.SetSelected(i18n.T("gui.settings_eq_treble"))
	default:
		v.eqSelect.SetSelected(i18n.T("gui.settings_eq_flat"))
	}
	if st.MaxDownloads > 0 {
		v.maxDLSelect.SetSelected(strconv.Itoa(st.MaxDownloads))
	}
	v.chatOverlayCheck.SetChecked(st.RoomChatOverlay)
	v.shareHashCheck.SetChecked(st.ShareLocalHash)
	if st.UpdateMode == "off" {
		v.updateModeSelect.SetSelected(i18n.T("gui.settings_update_mode_off"))
	} else {
		v.updateModeSelect.SetSelected(i18n.T("gui.settings_update_mode_notify"))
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

	v.renderTrustedLinks(st.TrustedLinks)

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

func (v *View) renderTrustedLinks(links []string) {
	v.trustedLinks = append([]string(nil), links...)
	if len(links) == 0 {
		v.trustedClearBtn.Disable()
		v.trustedBox.Objects = []fyne.CanvasObject{
			widget.NewLabel(i18n.T("gui.settings_trusted_empty")),
		}
		v.trustedBox.Refresh()
		return
	}
	v.trustedClearBtn.Enable()
	rows := make([]fyne.CanvasObject, 0, len(links))
	for _, raw := range links {
		link := raw
		lbl := widget.NewLabel(link)
		lbl.Truncation = fyne.TextTruncateEllipsis
		editBtn := widget.NewButtonWithIcon("", theme.DocumentCreateIcon(), func() {
			v.promptEditTrustedLink(link)
		})
		rmBtn := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			v.vm.RemoveTrustedLink(link)
		})
		rows = append(rows, container.NewBorder(nil, nil, nil, container.NewHBox(editBtn, rmBtn), lbl))
	}
	v.trustedBox.Objects = rows
	v.trustedBox.Refresh()
}

func (v *View) promptEditTrustedLink(oldURL string) {
	if v.win == nil {
		return
	}
	entry := widget.NewEntry()
	entry.SetText(oldURL)
	dialog.ShowCustomConfirm(
		i18n.T("gui.settings_trusted_edit"),
		i18n.T("gui.btn_save"),
		i18n.T("gui.btn_cancel"),
		entry,
		func(ok bool) {
			if ok && entry.Text != "" {
				v.vm.UpdateTrustedLink(oldURL, entry.Text)
			}
		},
		v.win,
	)
}
