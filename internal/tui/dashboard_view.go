package tui

import (
	"fmt"
	"math"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

var (
	accent   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "24", Dark: "117"}).Bold(true)
	muted    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "240", Dark: "248"})
	selected = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "17", Dark: "231"}).
			Background(lipgloss.AdaptiveColor{Light: "153", Dark: "24"}).Bold(true)
)

func (m *dashboard) View() string {
	th := m.activeTheme()
	width, height := max(1, m.width), max(1, m.height)
	footer := []string{m.shortcutLine(), m.statusLine(), m.playerLine(width)}
	if height == 1 {
		line := footer[1]
		if line == "" {
			line = footer[2]
		}
		return ansi.Truncate(line, width, "…")
	}
	if height < 6 {
		return fitDashboardLines(footer[:min(height, len(footer))], width)
	}

	header, _ := m.renderHeader(width, height)
	rule := th.Border.Render(strings.Repeat("─", width))
	var lines []string
	if m.useWideNav(width, height) {
		lines = []string{header, rule}
	} else {
		lines = []string{header, m.sectionLine(), rule}
	}
	capacity := height - len(lines) - 3
	showRoomPanels := capacity > 0 && m.tab == roomTab && !m.help && m.room.state.SupportsChat()
	var chat []string
	chatWidth := m.roomChatColumnWidth(width, height)
	if showRoomPanels && chatWidth == 0 {
		chat = m.chatPanel(width, min(8, max(1, capacity-2)), false)
		capacity -= len(chat)
	}
	queueKeys := m.roomQueueShortcutLine()
	if capacity > 1 && queueKeys != "" {
		capacity--
	} else {
		queueKeys = ""
	}
	if m.useWideNav(width, height) {
		lines = append(lines, m.renderWideBody(width, capacity, chatWidth)...)
	} else if chatWidth > 0 {
		lines = append(lines, m.roomChatColumns(width, chatWidth, capacity)...)
	} else {
		lines = append(lines, m.bodyLines(width, capacity)...)
	}
	lines = append(lines, footer[0])
	if queueKeys != "" {
		lines = append(lines, queueKeys)
	}
	if showRoomPanels && chatWidth == 0 {
		lines = append(lines, chat...)
	}
	lines = append(lines, footer[1:]...)
	return fitDashboardLines(lines, width)
}

func fitDashboardLines(lines []string, width int) string {
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}

func (m *dashboard) sectionLine() string {
	query := terminalLine(m.query)
	switch {
	case m.help:
		return accent.Render(i18n.T("tui.help_title"))
	case m.tab == searchTab && m.edit:
		return accent.Render(i18n.T("tui.search_prefix")) + query + accent.Render(inputCursor())
	case m.tab == searchTab && query != "":
		return accent.Render(i18n.T("tui.search_prefix")) + query
	case m.tab == roomTab && m.room.name != "":
		role := i18n.T("tui.room_member_role")
		if m.room.state.Owner {
			role = i18n.T("tui.room_owner_role")
		}
		label := terminalLine(m.room.name) + " · " + role
		if m.room.showMembers {
			label += " · " + i18n.T("tui.room_members_label")
		}
		return accent.Render(label)
	case m.tab == roomTab && m.room.server != "":
		label := m.room.serverName
		if label == "" {
			label = m.room.server
		}
		if m.room.username != "" {
			label += " · " + m.room.username
		}
		return accent.Render(terminalLine(label))
	case m.playlist != "":
		return accent.Render(terminalLine(m.playlist))
	default:
		return accent.Render(dashboardTabName(m.tab))
	}
}

func (m *dashboard) bodyLines(width, capacity int) []string {
	th := m.activeTheme()
	rows := m.displayRows()
	if m.help {
		rows = m.helpRows()
	}
	cover := strings.Split(m.cover, "\n")

	showCover := !m.help && width >= 60 && m.cover != ""
	bodyWidth := width
	if showCover {
		bodyWidth -= 19
	}
	offset := 0
	if m.help {
		offset = min(m.helpOffset, max(0, len(rows)-capacity))
	} else {
		offset = max(0, m.cursor-capacity+1)
	}
	lines := make([]string, capacity)
	for i := range lines {
		row := offset + i
		if row < len(rows) {
			text := terminalLine(rows[row])
			if m.help {
				lines[i] = "  " + text
			} else if row == m.cursor {
				marker := " › "
				if th.NoColor {
					marker = " > "
				}
				lines[i] = th.Selected.Render(padCells(marker+text, bodyWidth))
			} else {
				lines[i] = "   " + text
			}
		} else if i == 0 && len(rows) == 0 {
			lines[i] = th.Muted.Render("  " + m.emptyLabel())
		}
		if showCover && i < len(cover) {
			lines[i] = padCells(lines[i], bodyWidth) + "   " + cover[i]
		}
	}
	return lines
}

func padCells(text string, width int) string {
	text = ansi.Truncate(text, width, "…")
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

func (m *dashboard) displayRows() []string {
	var rows []string
	switch {
	case m.tab == roomTab:
		return m.roomRows()
	case m.tab == playlistTab && m.playlist == "":
		for _, p := range m.playlists {
			row := i18n.T("tui.playlist_tracks", p.Name, p.Count)
			if p.Offline {
				row += i18n.T("tui.playlist_offline")
			} else {
				row += i18n.T("tui.playlist_streaming")
			}
			rows = append(rows, row)
		}
		return m.accountPlaylistRows(rows)
	case m.tab == downloadTab:
		for _, j := range m.jobs {
			rows = append(rows, j.label()+"  ·  "+j.title)
		}
	case m.tab == settingsTab:
		return m.settingsRows()
	default:
		for _, track := range m.visibleTracks() {
			row := track.Title
			if track.Artist != "" {
				row += "  —  " + track.Artist
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func (m *dashboard) emptyLabel() string {
	switch m.tab {
	case searchTab:
		if m.status != "" {
			return ""
		}
		if m.query != "" && !m.edit {
			return i18n.T("tui.search_no_results")
		}
		if !m.edit {
			return i18n.T("tui.search_hint_idle")
		}
		return i18n.T("tui.search_hint_edit")
	case libraryTab:
		return i18n.T("tui.library_empty")
	case playlistTab:
		if m.playlist != "" {
			return i18n.T("tui.playlist_empty")
		}
		return i18n.T("tui.playlist_empty_list")
	case queueTab:
		return i18n.T("tui.queue_empty")
	case roomTab:
		if m.room.cancel != nil {
			return i18n.T("tui.room_empty_queue")
		}
		if m.room.server != "" {
			return i18n.T("tui.room_empty_lobby")
		}
		return i18n.T("tui.room_no_saved_servers")
	default:
		return i18n.T("tui.downloads_empty")
	}
}

func (m *dashboard) statusLine() string {
	switch {
	case m.promptAction != nil && (!m.composingChat() || m.height < 10):
		input := terminalLine(m.input)
		if m.promptSecret && input != "" {
			input = "••••••••"
		} else if m.prompt == i18n.T("tui.room_server_prompt") {
			if address, _, hasToken := strings.Cut(input, "#"); hasToken {
				input = address + "#••••••••"
			}
		}
		return accent.Render(m.prompt+" › ") + input + inputCursor()
	case m.room.playlistStatus != "":
		return terminalLine(m.room.playlistStatus)
	case m.tab == roomTab:
		if m.room.cancel != nil && m.room.state.Gate != nil && !m.roomExternalWaiting() {
			gate := m.room.state.Gate
			return muted.Render(i18n.T("tui.room_events_label")+" · ") + i18n.T("tui.room_gate_waiting", gate.Ready, gate.Total, int(math.Ceil(gate.ExpiresIn)))
		}
		if m.room.cancel != nil && m.room.status != "" {
			return muted.Render(i18n.T("tui.room_events_label")+" · ") + terminalLine(m.room.status)
		}
		if m.room.status != "" {
			return terminalLine(m.room.status)
		}
		return m.updateStatusLine()
	default:
		if m.updateCritical && m.updateBanner != "" {
			return accent.Render(terminalLine(m.updateBanner))
		}
		if m.status != "" {
			return terminalLine(m.status)
		}
		return m.updateStatusLine()
	}
}

func (m *dashboard) updateStatusLine() string {
	if m.updateBanner == "" {
		return ""
	}
	if m.updateCritical {
		return accent.Render(terminalLine(m.updateBanner))
	}
	return muted.Render(terminalLine(m.updateBanner))
}

func (m *dashboard) shortcutLine() string {
	switch {
	case m.help:
		return muted.Render(i18n.T("tui.help_footer"))
	case m.tab == roomTab:
		if m.room.cancel != nil {
			return muted.Render(i18n.T("tui.video_shortcut")+" · ") + m.roomShortcutLine()
		}
		return m.roomShortcutLine()
	case m.edit:
		return muted.Render(i18n.T("tui.search_edit_footer"))
	case m.tab == playlistTab && m.playlist == "" && m.accountEnabled:
		if m.room.cancel != nil {
			return muted.Render(i18n.T("tui.account_playlist_list_keys") + i18n.T("tui.room_browse_shortcuts"))
		}
		return muted.Render(i18n.T("tui.account_playlist_list_keys") + i18n.T("tui.playlist_list_shortcuts"))
	case m.tab == playlistTab && m.accountPlaylistID != "" && m.room.cancel == nil:
		return muted.Render(i18n.T("tui.account_playlist_track_keys"))
	case m.tab == playlistTab && m.playlist == "" && m.room.cancel == nil:
		return muted.Render(i18n.T("tui.playlist_list_shortcuts"))
	case m.tab == playlistTab && m.playlist != "" && m.room.cancel != nil:
		return muted.Render(i18n.T("tui.room_open_playlist_shortcuts"))
	case m.room.cancel != nil && (m.tab == searchTab || m.tab == libraryTab || m.tab == playlistTab):
		return muted.Render(i18n.T("tui.room_browse_shortcuts"))
	case m.tab == settingsTab:
		return muted.Render(i18n.T("tui.settings_footer"))
	default:
		return muted.Render(i18n.T("tui.main_footer"))
	}
}

func (m *dashboard) playerLine(width int) string {
	track := m.current
	position, paused := m.position, m.paused
	if m.room.state.Video != "" {
		track.Title, track.Duration = m.roomMediaState().Title, m.room.state.Duration
		position, paused = m.room.state.Position, m.room.state.Paused
	}
	title := terminalLine(track.Title)
	if title == "" {
		title = i18n.T("tui.nothing_playing")
	} else if paused {
		title = accent.Render("Ⅱ") + " " + title
	} else {
		title = accent.Render("▶") + " " + title
	}
	right := i18n.T("tui.volume", m.volume)
	if track.Title != "" && width >= 32 {
		right = timeLabel(position) + " / " + timeLabel(track.Duration) + "   " + right
	}
	if width >= 73 {
		if m.shuffled && m.room.cancel == nil {
			right += "   " + i18n.T("tui.shuffle_label")
		}
		if m.repeat != 0 && m.room.cancel == nil {
			repeatMode := i18n.T("tui.repeat_one")
			if m.repeat == 2 {
				repeatMode = i18n.T("tui.repeat_all")
			}
			right += "   " + i18n.T("tui.repeat_label", repeatMode)
		}
		if track.Duration > 0 {
			const segments = 8
			filled := max(0, min(segments, int(position/track.Duration*segments)))
			right = accent.Render(strings.Repeat("━", filled)) +
				muted.Render(strings.Repeat("─", segments-filled)) + "  " + right
		}
	}
	if width < ansi.StringWidth(right)+12 {
		return title
	}
	return padCells(title, width-ansi.StringWidth(right)-2) + "  " + right
}

func terminalLine(text string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r >= 127 && r < 160 {
			return ' '
		}
		return r
	}, text)
}

func timeLabel(seconds float64) string {
	if seconds <= 0 {
		return "0:00"
	}
	n := int(seconds)
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

func inputCursor() string {
	if runtime.GOOS == "windows" {
		return "|"
	}
	return "▏"
}
