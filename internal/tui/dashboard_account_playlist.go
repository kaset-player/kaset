package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

type accountCatalogMsg struct {
	catalog app.AccountPlaylistCatalog
	err     error
}

type accountTracksMsg struct {
	id   string
	rows []youtube.Result
	err  error
}

func (m *dashboard) loadAccountCatalog(refresh bool) tea.Cmd {
	if m.accountBusy {
		return nil
	}
	m.accountBusy = true
	if refresh {
		m.accountStatus = i18n.T("tui.account_playlist_loading")
	}
	return func() tea.Msg {
		catalog, err := m.svc.AccountPlaylists(m.ctx, refresh)
		return accountCatalogMsg{catalog, err}
	}
}

func (m *dashboard) accountSelection() (youtube.AccountPlaylist, bool) {
	i := m.cursor - len(m.playlists) - 1
	if m.tab == playlistTab && m.playlist == "" && i >= 0 && i < len(m.accountLists) {
		return m.accountLists[i], true
	}
	return youtube.AccountPlaylist{}, false
}

func (m *dashboard) openAccountPlaylist(list youtube.AccountPlaylist) tea.Cmd {
	m.playlist, m.accountPlaylistID, m.tracks, m.cursor = list.Title, list.ID, nil, 0
	m.status = i18n.T("tui.account_playlist_loading")
	return func() tea.Msg {
		rows, err := m.svc.AccountPlaylistTracks(m.ctx, list.ID)
		return accountTracksMsg{list.ID, rows, err}
	}
}

func (m *dashboard) accountPlaylistKey(key string) (tea.Cmd, bool) {
	if m.tab != playlistTab || m.help {
		return nil, false
	}
	if m.playlist == "" {
		if key == "R" && m.accountEnabled {
			return m.loadAccountCatalog(true), true
		}
		if key == "enter" {
			if list, ok := m.accountSelection(); ok {
				return m.openAccountPlaylist(list), true
			}
		}
	}
	if m.accountPlaylistID != "" {
		switch key {
		case "x", "o":
			return nil, true
		case "D":
			for _, track := range m.tracks {
				m.enqueueDownload(track)
			}
			return m.startJobs(), true
		}
	}
	return nil, false
}

func (m *dashboard) accountPlaylistRows(rows []string) []string {
	if !m.accountEnabled {
		return rows
	}
	label := i18n.T("tui.account_playlist_section")
	if m.accountStatus != "" {
		label += " · " + m.accountStatus
	} else if len(m.accountLists) == 0 {
		label += " · " + i18n.T("tui.account_playlist_refresh")
	}
	rows = append(rows, label)
	for _, list := range m.accountLists {
		rows = append(rows, "  "+list.Title)
	}
	return rows
}
