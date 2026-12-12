package tui

import (
	"fmt"
	"strings"
)

const (
	wideLayoutMinWidth = 110
	navColumnWidth     = 18
)

func (m *dashboard) useWideNav(width, height int) bool {
	return !m.help && width >= wideLayoutMinWidth && height >= 12 && m.roomChatColumnWidth(width, height) == 0
}

func (m *dashboard) renderWideBody(width, capacity int) []string {
	th := m.activeTheme()
	divider := th.Border.Render(" │ ")
	centerWidth := max(20, width-navColumnWidth-3)

	nav := make([]string, capacity)
	for i := 0; i < capacity; i++ {
		if i < len(dashboardTabs) {
			prefix := "  "
			label := fmt.Sprintf("%d %s", i+1, dashboardTabs[i])
			if i == m.tab {
				if th.NoColor {
					prefix = "> "
				} else {
					prefix = "› "
				}
				nav[i] = th.Selected.Render(padCells(prefix+label, navColumnWidth))
			} else {
				nav[i] = th.Muted.Render(padCells(prefix+label, navColumnWidth))
			}
		} else {
			nav[i] = strings.Repeat(" ", navColumnWidth)
		}
	}

	center := m.bodyLines(centerWidth, capacity)
	lines := make([]string, capacity)
	for i := 0; i < capacity; i++ {
		lines[i] = padCells(nav[i], navColumnWidth) + divider + padCells(center[i], centerWidth)
	}
	return lines
}
