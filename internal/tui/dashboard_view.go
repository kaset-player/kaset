package tui

import (
	"fmt"
	"math"
	"runtime"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

var (
	accent   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "24", Dark: "117"}).Bold(true)
	muted    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "240", Dark: "248"})
	selected = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "17", Dark: "231"}).
			Background(lipgloss.AdaptiveColor{Light: "153", Dark: "24"}).Bold(true)
)

var dashboardTabs = [...]string{"Ara", "Kütüphane", "Playlistler", "Kuyruk", "İndirmeler", roomTabLabel}

func (m *dashboard) View() string {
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

	tabs := make([]string, 0, len(dashboardTabs))
	for i, name := range dashboardTabs {
		label := fmt.Sprintf("%d %s", i+1, name)
		if width < 76 && i != m.tab {
			label = fmt.Sprint(i + 1)
		}
		if i == m.tab {
			label = accent.Render("[" + label + "]")
		}
		tabs = append(tabs, label)
	}
	header := accent.Render("kaset") + "  " + strings.Join(tabs, "  ")
	lines := []string{header, m.sectionLine(), muted.Render(strings.Repeat("─", width))}
	capacity := height - 6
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
	if chatWidth > 0 {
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
		return accent.Render("Klavye kısayolları")
	case m.tab == searchTab && m.edit:
		return accent.Render("Ara › ") + query + accent.Render(inputCursor())
	case m.tab == searchTab && query != "":
		return accent.Render("Ara › ") + query
	case m.tab == roomTab && m.room.name != "":
		role := roomMemberRole
		if m.room.state.Owner {
			role = roomOwnerRole
		}
		label := terminalLine(m.room.name) + " · " + role
		if m.room.showMembers {
			label += " · " + roomMembersLabel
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
		return accent.Render(dashboardTabs[m.tab])
	}
}

func (m *dashboard) bodyLines(width, capacity int) []string {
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
				lines[i] = selected.Render(padCells(" › "+text, bodyWidth))
			} else {
				lines[i] = "   " + text
			}
		} else if i == 0 && len(rows) == 0 {
			lines[i] = muted.Render("  " + m.emptyLabel())
		}
		if showCover && i < len(cover) {
			lines[i] = padCells(lines[i], bodyWidth) + "   " + cover[i]
		}
	}
	return lines
}

func (m *dashboard) helpRows() []string {
	if m.tab == roomTab && m.room.cancel != nil {
		rows := []string{roomHelpNavigation, videoHelp, roomHelpExternal}
		if m.room.state.SupportsChat() {
			rows = append(rows, roomChatHelp, roomHelpChatHistory)
		}
		if m.canControlRoom() {
			rows = append(rows, roomHelpPlayback, roomHelpTracks, roomHelpQueueEdit)
		}
		if m.room.state.Owner || m.room.state.CanAppend {
			rows = append(rows, roomHelpAdd, roomHelpInsert)
		}
		if m.room.state.Owner {
			rows = append(rows, roomHelpKick)
		}
		return rows
	}
	return []string{
		videoHelp,
		"1–6  Sekmeler      /  Ara        j/k veya ↑/↓  Gezin",
		"Enter  Çal         Space  Duraklat / devam",
		"n/p  Sonraki / önceki   ←/→  Sar   +/−  Ses",
		"s  Karıştır   r  Tekrar   d  İndir",
		"a  Playlist’e ekle   x  Çıkar   o  Offline yap",
		"c  Playlist oluştur   e  Seçili şarkıyı odaya ekle",
		"E  Açık playlist’i odaya ekle",
		"a  Oda kuyruğuna araya ekle   i  Ekleme yerini işaretle",
		"u  Oda üyeleri   x  Seçili üyeyi veya şarkıyı çıkar",
		"z  Oda kuyruğunu temizle",
		roomChatHelp,
		"Esc veya ?  Yardımı kapat   q  Çık",
	}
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
			row := fmt.Sprintf("%s  ·  %d şarkı", p.Name, p.Count)
			if p.Offline {
				row += "  ·  Çevrimdışı"
			} else {
				row += playlistStreamingLabel
			}
			rows = append(rows, row)
		}
		return m.accountPlaylistRows(rows)
	case m.tab == downloadTab:
		for _, j := range m.jobs {
			rows = append(rows, j.state+"  ·  "+j.title)
		}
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
			return "Sonuç bulunamadı."
		}
		return "Şarkı veya sanatçı adı yazıp Enter’a bas."
	case libraryTab:
		return "İndirilen şarkılar burada görünür."
	case playlistTab:
		if m.playlist != "" {
			return "Bu playlist boş."
		}
		return playlistEmptyLabel
	case queueTab:
		return "Çalmak için bir şarkı seç."
	case roomTab:
		if m.room.cancel != nil {
			return roomEmptyQueue
		}
		if m.room.server != "" {
			return roomEmptyLobby
		}
		return roomNoSavedServers
	default:
		return "İndirmek için bir sonuç seçip d tuşuna bas."
	}
}

func (m *dashboard) statusLine() string {
	switch {
	case m.promptAction != nil && (!m.composingChat() || m.height < 10):
		input := terminalLine(m.input)
		if m.promptSecret && input != "" {
			input = "••••••••"
		} else if m.prompt == roomServerPrompt {
			if address, _, hasToken := strings.Cut(input, "#"); hasToken {
				input = address + "#••••••••"
			}
		}
		return accent.Render(m.prompt+" › ") + input + inputCursor()
	case m.room.playlistStatus != "":
		return terminalLine(m.room.playlistStatus)
	case m.tab == roomTab:
		if m.room.cancel != nil && m.room.state.Gate != nil && !strings.HasPrefix(m.room.status, "Harici bağlantı bekliyor") {
			gate := m.room.state.Gate
			return muted.Render(roomEventsLabel+" · ") + fmt.Sprintf(roomGateWaiting, gate.Ready, gate.Total, int(math.Ceil(gate.ExpiresIn)))
		}
		if m.room.cancel != nil && m.room.status != "" {
			return muted.Render(roomEventsLabel+" · ") + terminalLine(m.room.status)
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
		return muted.Render("Esc Kapat · ↑/↓ Kaydır")
	case m.tab == roomTab:
		if m.room.cancel != nil {
			return muted.Render(videoShortcut+" · ") + m.roomShortcutLine()
		}
		return m.roomShortcutLine()
	case m.edit:
		return muted.Render("Enter Ara    Esc Kısayollara dön")
	case m.tab == playlistTab && m.playlist == "" && m.accountEnabled:
		if m.room.cancel != nil {
			return muted.Render(accountPlaylistListKeys + roomBrowseShortcuts)
		}
		return muted.Render(accountPlaylistListKeys + playlistListShortcuts)
	case m.tab == playlistTab && m.accountPlaylistID != "" && m.room.cancel == nil:
		return muted.Render(accountPlaylistTrackKeys)
	case m.tab == playlistTab && m.playlist == "" && m.room.cancel == nil:
		return muted.Render(playlistListShortcuts)
	case m.tab == playlistTab && m.playlist != "" && m.room.cancel != nil:
		return muted.Render(roomOpenPlaylistShortcuts)
	case m.room.cancel != nil && (m.tab == searchTab || m.tab == libraryTab || m.tab == playlistTab):
		return muted.Render(roomBrowseShortcuts)
	default:
		return muted.Render("/ Ara    Enter Çal    v Video    d İndir    ? Yardım    q Çık")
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
		title = "Çalan şarkı yok"
	} else if paused {
		title = accent.Render("Ⅱ") + " " + title
	} else {
		title = accent.Render("▶") + " " + title
	}
	right := fmt.Sprintf("Ses %d%%", m.volume)
	if track.Title != "" && width >= 32 {
		right = timeLabel(position) + " / " + timeLabel(track.Duration) + "   " + right
	}
	if width >= 73 {
		if m.shuffled && m.room.cancel == nil {
			right += "   Karışık"
		}
		if m.repeat != 0 && m.room.cancel == nil {
			right += "   Tekrar " + [...]string{"", "Bir", "Tümü"}[m.repeat]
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
