package tui

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

func (m *dashboard) settingsRows() []string {
	themeName := m.activeTheme().Name
	langCode := i18n.Current()
	langLabel := i18n.T("lang.name")
	if langLabel == "lang.name" {
		langLabel = langCode
	}
	colorMode := i18n.T("settings.color_mode_color")
	if m.activeTheme().NoColor {
		colorMode = i18n.T("settings.color_mode_nocolor")
	}
	updateMode := m.prefs.UpdateMode
	if updateMode == "" {
		updateMode = "notify"
	}
	cookies := i18n.T("settings.cookies_off")
	if m.prefs.BrowserCookies {
		cookies = i18n.T("settings.cookies_configured")
	}
	audioFormat := m.prefs.AudioFormat
	if audioFormat == "" {
		audioFormat = "opus"
	}
	musicDir := m.prefs.MusicDir
	if musicDir == "" {
		musicDir = "~/Music/kaset"
	}
	shareHash := i18n.T("settings.local_hash_off")
	if m.prefs.ShareLocalHash {
		shareHash = i18n.T("settings.local_hash_on")
	}

	items := [][2]string{
		{i18n.T("settings.theme"), i18n.T("settings.theme_hint", themeName)},
		{i18n.T("settings.language"), i18n.T("settings.language_hint", langLabel)},
		{i18n.T("settings.color_mode"), colorMode},
		{i18n.T("settings.update_check"), updateMode},
		{i18n.T("settings.audio_format"), audioFormat},
		{i18n.T("settings.music_dir"), musicDir},
		{i18n.T("settings.browser_cookies"), cookies},
		{i18n.T("settings.local_hash"), shareHash},
		{i18n.T("settings.volume"), fmt.Sprintf("%d%%", m.volume)},
	}
	labelWidth := 0
	for _, item := range items {
		if w := ansi.StringWidth(item[0]); w > labelWidth {
			labelWidth = w
		}
	}
	rows := make([]string, 0, len(items))
	for _, item := range items {
		rows = append(rows, padCells(item[0], labelWidth)+" · "+item[1])
	}
	return rows
}

func (m *dashboard) settingsKey(k string) (tea.Cmd, bool) {
	if m.tab != settingsTab || k != "enter" {
		return nil, false
	}
	switch m.cursor {
	case 0:
		cur := m.activeTheme().Name
		idx := slices.Index(AvailableThemes, cur)
		next := AvailableThemes[(idx+1)%len(AvailableThemes)]
		m.prefs.Theme = next
		m.theme = ResolveTheme(next, m.noColor)
		m.status = i18n.T("settings.theme_status", next)
		if m.svc == nil {
			return nil, true
		}
		return func() tea.Msg { return operationErr{m.svc.SaveTheme(next)} }, true
	case 1:
		langs := i18n.AvailableLanguages()
		if len(langs) == 0 {
			return nil, true
		}
		cur := i18n.Current()
		idx := slices.Index(langs, cur)
		next := langs[(idx+1)%len(langs)]
		i18n.Set(next)
		m.prefs.Language = next
		m.status = i18n.T("settings.language_status", i18n.T("lang.name"))
		if m.svc == nil {
			return nil, true
		}
		return func() tea.Msg { return operationErr{m.svc.SaveLanguage(next)} }, true
	case 3:
		next := "off"
		if m.prefs.UpdateMode == "off" {
			next = "notify"
		}
		m.prefs.UpdateMode = next
		m.status = i18n.T("settings.update_check") + ": " + next
		if m.svc == nil {
			return nil, true
		}
		return func() tea.Msg { return operationErr{m.svc.SaveUpdateMode(next)} }, true
	}
	return nil, false
}
