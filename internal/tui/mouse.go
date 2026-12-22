package tui

import (
	"context"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
)

func (m *dashboard) handleMouse(msg tea.MouseMsg) tea.Cmd {
	if m.edit || m.promptAction != nil {
		return nil
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if m.help {
			m.helpOffset = max(0, m.helpOffset-1)
			return nil
		}
		if m.cursor > 0 {
			m.cursor--
			return m.preview()
		}
		return nil
	case tea.MouseButtonWheelDown:
		if m.help {
			maxOffset := max(0, len(m.helpRows())-max(1, m.height-6))
			m.helpOffset = min(maxOffset, m.helpOffset+1)
			return nil
		}
		if count := m.rowCount(); m.cursor+1 < count {
			m.cursor++
			return m.preview()
		}
		return nil
	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return nil
		}
		return m.handleLeftClick(msg.X, msg.Y)
	}
	return nil
}

func (m *dashboard) handleLeftClick(x, y int) tea.Cmd {
	if m.help {
		return nil
	}
	// Click on bottom player line -> seek if clicking on progress bar area.
	if m.height >= 6 && y == m.height-1 {
		return m.seekFromClick(x)
	}
	// Click on top tab bar in narrow layout (when left sidebar is hidden).
	if y == 0 && !m.useWideNav(m.width, m.height) {
		_, spans := m.renderHeader(max(1, m.width), max(1, m.height))
		for _, span := range spans {
			if x >= span.start && x < span.end {
				return m.switchTab(span.tab)
			}
		}
		return nil
	}
	startRow := m.bodyStartRow(m.width, m.height)
	bodyRow := y - startRow
	if bodyRow < 0 {
		return nil
	}
	capacity := max(1, m.height-startRow-3)
	if bodyRow >= capacity {
		return nil
	}
	// Click on left navigation sidebar in wide layout.
	if m.useWideNav(m.width, m.height) && x < navColumnWidth {
		if bodyRow < len(dashboardTabNames()) {
			return m.switchTab(bodyRow)
		}
		return nil
	}
	// Click on list row -> select item.
	offset := max(0, m.cursor-capacity+1)
	target := offset + bodyRow
	if target >= 0 && target < m.rowCount() {
		m.cursor = target
		return m.preview()
	}
	return nil
}

func (m *dashboard) seekFromClick(x int) tea.Cmd {
	duration := m.current.Duration
	if m.room.state.Video != "" {
		duration = m.room.state.Duration
	}
	if duration <= 0 || m.width < 73 {
		return nil
	}
	// Right-side progress bar sits inside the right half of the player line.
	barStart := m.width / 2
	barWidth := max(1, m.width-barStart)
	if x < barStart {
		return nil
	}
	ratio := float64(x-barStart) / float64(barWidth)
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	target := ratio * duration
	if m.room.cancel != nil {
		if !m.canControlRoom() {
			return nil
		}
		return m.controlRoom("seek", &target)
	}
	if m.playing != nil {
		m.position = target
		return m.control(func(ctx context.Context, p *app.Playback) error {
			return p.SeekTo(ctx, target)
		})
	}
	return nil
}

func (m *dashboard) switchTab(tab int) tea.Cmd {
	m.accountPlaylistID = ""
	m.tab, m.cursor, m.playlist = tab, 0, ""
	if m.showChat() {
		m.room.chatRead = m.room.chatLatest
	}
	return tea.Batch(m.loadTab(), m.preview())
}
