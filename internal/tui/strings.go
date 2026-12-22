package tui

import "github.com/kaset-player/kaset/internal/core/i18n"

func dashboardTabNames() [7]string {
	return [7]string{
		i18n.T("tui.tab_search"),
		i18n.T("tui.tab_library"),
		i18n.T("tui.tab_playlists"),
		i18n.T("tui.tab_queue"),
		i18n.T("tui.tab_downloads"),
		i18n.T("tui.tab_together"),
		i18n.T("tui.tab_settings"),
	}
}

func dashboardTabName(idx int) string {
	tabs := dashboardTabNames()
	if idx < 0 || idx >= len(tabs) {
		return ""
	}
	return tabs[idx]
}
