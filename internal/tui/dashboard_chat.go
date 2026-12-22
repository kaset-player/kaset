package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

type roomChatResult struct {
	id  int
	err error
}

func (m *dashboard) showChat() bool {
	return m.tab == roomTab && !m.help && m.room.chatOpen
}

func (m *dashboard) updateRoomChat(state app.RoomState) {
	if !state.SupportsChat() {
		m.room.chatOpen = false
		return
	}
	last := m.room.chatLatest
	for _, message := range state.Chat {
		last = max(last, message.ID)
	}
	if !m.room.state.SupportsChat() || m.showChat() {
		m.room.chatRead = last
	}
	m.room.chatLatest = last
}

func (m *dashboard) chatKey(key string) (tea.Cmd, bool) {
	if m.room.cancel == nil || m.help {
		return nil, false
	}
	if key == "enter" && m.showChat() {
		key = "m"
	}
	switch key {
	case "t", "m":
		if !m.room.state.SupportsChat() {
			m.room.status = i18n.T("tui.room_chat_upgrade")
			return nil, true
		}
		m.room.chatOpen = key == "m" || !m.room.chatOpen
		m.room.chatScroll = 0
		if m.room.chatOpen {
			m.room.chatRead = m.room.chatLatest
		}
		if key == "m" {
			m.prompt, m.input = i18n.T("tui.room_chat_prompt"), ""
			m.promptAction = m.sendRoomChat
		}
		return nil, true
	case "pgup", "pgdown":
		if m.showChat() {
			delta := 5
			if key == "pgdown" {
				delta = -delta
			}
			width := max(1, m.width)
			if column := m.roomChatColumnWidth(width, m.height); column > 0 {
				width = column
			}
			m.room.chatScroll = min(max(0, len(m.wrappedChat(width))-1), max(0, m.room.chatScroll+delta))
			return nil, true
		}
	}
	return nil, false
}

func (m *dashboard) sendRoomChat(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	ctx, invite, id := m.room.ctx, m.room.invite, m.room.id
	return func() tea.Msg {
		return roomChatResult{id: id, err: m.svc.SendRoomChat(ctx, invite, text)}
	}
}

func (m *dashboard) chatHeading() string {
	label := i18n.T("tui.room_chat_label")
	if unread := m.room.chatLatest - m.room.chatRead; unread != 0 {
		label += fmt.Sprintf(" (%d)", unread)
	}
	if m.showChat() {
		return accent.Render(label) + muted.Render(i18n.T("tui.room_chat_close"))
	}
	return muted.Render(label + i18n.T("tui.room_chat_open"))
}

func (m *dashboard) composingChat() bool {
	return m.showChat() && m.promptAction != nil && m.prompt == i18n.T("tui.room_chat_prompt")
}

func (m *dashboard) chatPanel(width, capacity int, fixed bool) []string {
	if capacity <= 0 {
		return nil
	}
	lines := []string{m.chatHeading()}
	if !m.showChat() || capacity == 1 {
		return lines
	}
	chatInput := i18n.T("tui.room_chat_input")
	keys := muted.Render(i18n.T("tui.room_chat_keys"))
	input := muted.Render(chatInput)
	if m.composingChat() {
		keys = muted.Render(i18n.T("tui.room_chat_compose_keys"))
		text := terminalLine(m.input)
		length := ansi.StringWidth(text)
		available := max(0, width-ansi.StringWidth(chatInput)-1)
		input = accent.Render(chatInput) + ansi.Cut(text, max(0, length-available), length) + inputCursor()
	}
	footer := []string{keys, input}
	if m.room.chatStatus != "" {
		footer = append([]string{terminalLine(m.room.chatStatus)}, footer...)
	}
	footer = footer[max(0, len(footer)-(capacity-1)):]
	lines = append(lines, m.chatLines(width, capacity-1-len(footer))...)
	if fixed {
		lines = append(lines, make([]string, capacity-len(lines)-len(footer))...)
	}
	return append(lines, footer...)
}

func (m *dashboard) chatLines(width, capacity int) []string {
	if !m.showChat() || capacity <= 0 {
		return nil
	}
	if len(m.room.state.Chat) == 0 {
		return []string{muted.Render(i18n.T("tui.room_chat_empty"))}
	}
	lines := m.wrappedChat(width)
	end := len(lines) - min(m.room.chatScroll, len(lines)-1)
	return lines[max(0, end-capacity):end]
}

func (m *dashboard) wrappedChat(width int) []string {
	var lines []string
	for _, message := range m.room.state.Chat {
		sender := terminalLine(message.Username)
		if message.System {
			sender = accent.Render("[" + sender + "]")
		}
		row := fmt.Sprintf("  %s  %s: %s", message.SentAt.Local().Format("15:04"), sender, terminalLine(message.Text))
		lines = append(lines, strings.Split(ansi.Hardwrap(row, width, true), "\n")...)
	}
	return lines
}

func (m *dashboard) roomChatColumnWidth(width, height int) int {
	if width < 100 || height < 12 || !m.showChat() || !m.room.state.SupportsChat() {
		return 0
	}
	avail := width
	if m.useWideNav(width, height) {
		avail = width - navColumnWidth - 4
	}
	if avail < 68 {
		return 0
	}
	return min(54, avail/3+4)
}

func (m *dashboard) roomChatColumns(width, chatWidth, capacity int) []string {
	divider := muted.Render(" │ ")
	playlistWidth := width - chatWidth - ansi.StringWidth(divider)
	lines := m.bodyLines(playlistWidth, capacity)
	chat := m.chatPanel(chatWidth, capacity, true)
	for i := range lines {
		right := ""
		if i < len(chat) {
			right = ansi.Truncate(chat[i], chatWidth, "…")
		}
		lines[i] = padCells(lines[i], playlistWidth) + divider + right
	}
	return lines
}
