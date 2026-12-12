package tui

import (
	"fmt"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *dashboard) settingsRows() []string {
	themeName := m.activeTheme().Name
	colorMode := "Renkli"
	if m.activeTheme().NoColor {
		colorMode = "Renksiz (NO_COLOR)"
	}
	updateMode := m.prefs.UpdateMode
	if updateMode == "" {
		updateMode = "notify"
	}
	cookies := "Kapalı"
	if m.prefs.BrowserCookies {
		cookies = "Yapılandırılmış (yalnızca YouTube)"
	}
	audioFormat := m.prefs.AudioFormat
	if audioFormat == "" {
		audioFormat = "opus"
	}
	musicDir := m.prefs.MusicDir
	if musicDir == "" {
		musicDir = "~/Music/kaset"
	}
	shareHash := "Kapalı"
	if m.prefs.ShareLocalHash {
		shareHash = "Açık (SHA-256)"
	}
	return []string{
		fmt.Sprintf("Tema               · %s (Enter ile değiştir)", themeName),
		fmt.Sprintf("Renk modu          · %s", colorMode),
		fmt.Sprintf("Güncelleme denetimi· %s", updateMode),
		fmt.Sprintf("Ses biçimi         · %s", audioFormat),
		fmt.Sprintf("Müzik dizini       · %s", musicDir),
		fmt.Sprintf("Tarayıcı çerezleri · %s", cookies),
		fmt.Sprintf("Yerel özet paylaşım· %s", shareHash),
		fmt.Sprintf("Ses seviyesi       · %d%%", m.volume),
	}
}

func (m *dashboard) settingsKey(k string) (tea.Cmd, bool) {
	if m.tab != settingsTab {
		return nil, false
	}
	if k == "enter" && m.cursor == 0 {
		cur := m.activeTheme().Name
		idx := slices.Index(AvailableThemes, cur)
		next := AvailableThemes[(idx+1)%len(AvailableThemes)]
		m.prefs.Theme = next
		m.theme = ResolveTheme(next, m.noColor)
		m.status = "Tema: " + next
		return nil, true
	}
	return nil, false
}
