package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type tabHitSpan struct {
	tab   int
	start int
	end   int
}

func (m *dashboard) bodyStartRow(width, height int) int {
	if m.useWideNav(width, height) {
		return 2
	}
	return 3
}

func (m *dashboard) renderHeader(width, height int) (string, []tabHitSpan) {
	th := m.activeTheme()
	if m.useWideNav(width, height) {
		return th.Accent.Render("kaset") + "  " + th.Muted.Render("·") + "  " + m.sectionLine(), nil
	}
	tabNames := dashboardTabNames()
	tabs := make([]string, 0, len(tabNames))
	spans := make([]tabHitSpan, 0, len(tabNames))
	col := ansi.StringWidth("kaset  ")
	for i, name := range tabNames {
		raw := fmt.Sprintf("%d %s", i+1, name)
		if width < 86 && i != m.tab {
			raw = fmt.Sprint(i + 1)
		}
		if i == m.tab {
			raw = "[" + raw + "]"
		}
		w := ansi.StringWidth(raw)
		spans = append(spans, tabHitSpan{tab: i, start: col, end: col + w})
		col += w + 2
		if i == m.tab {
			tabs = append(tabs, th.Accent.Render(raw))
		} else {
			tabs = append(tabs, raw)
		}
	}
	return th.Accent.Render("kaset") + "  " + strings.Join(tabs, "  "), spans
}

const (
	wideLayoutMinWidth = 110
	navColumnWidth     = 18
)

func (m *dashboard) useWideNav(width, height int) bool {
	return !m.help && width >= wideLayoutMinWidth && height >= 12
}

func (m *dashboard) renderWideBody(width, capacity, chatWidth int) []string {
	th := m.activeTheme()
	divider := th.Border.Render(" │ ")
	// Leave 1 column of right-edge margin so wide emojis or cover art never trigger terminal line-wrap.
	centerWidth := max(20, width-navColumnWidth-4)

	tabNames := dashboardTabNames()
	nav := make([]string, capacity)
	for i := 0; i < capacity; i++ {
		if i < len(tabNames) {
			prefix := "  "
			label := fmt.Sprintf("%d %s", i+1, tabNames[i])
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

	var center []string
	if chatWidth > 0 {
		center = m.roomChatColumns(centerWidth, min(chatWidth, max(24, centerWidth/2)), capacity)
	} else {
		center = m.bodyLines(centerWidth, capacity)
	}
	lines := make([]string, capacity)
	for i := 0; i < capacity; i++ {
		lines[i] = padCells(nav[i], navColumnWidth) + divider + ansi.Truncate(center[i], centerWidth, "…")
	}
	return lines
}
