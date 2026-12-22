package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func TestResponsiveLayoutAtStandardSizes(t *testing.T) {
	tracks := []youtube.Result{
		{ID: "aaaaaaaaaaa", Title: "Parça Bir", Artist: "Sanatçı A", Duration: 185},
		{ID: "bbbbbbbbbbb", Title: "Parça İki", Artist: "Sanatçı B", Duration: 240},
	}
	for _, tc := range []struct {
		name          string
		width, height int
		wantSidebar   bool
	}{
		{"80x24 narrow", 80, 24, false},
		{"120x40 wide", 120, 40, true},
		{"200x50 ultrawide", 200, 50, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := dashboard{
				width: tc.width, height: tc.height,
				results: tracks, current: tracks[0], position: 45, volume: 70,
				cover: strings.Repeat("▀", 16),
			}
			out := m.View()
			lines := strings.Split(out, "\n")
			if len(lines) > tc.height {
				t.Fatalf("%s: got %d lines, max %d", tc.name, len(lines), tc.height)
			}
			for i, line := range lines {
				if w := ansi.StringWidth(line); w > tc.width {
					t.Fatalf("%s line %d: width %d > %d", tc.name, i, w, tc.width)
				}
			}
			plain := ansi.Strip(out)
			hasDivider := strings.Contains(plain, " │ ")
			if hasDivider != tc.wantSidebar {
				t.Fatalf("%s: sidebar divider=%t, want %t", tc.name, hasDivider, tc.wantSidebar)
			}
			if !strings.Contains(plain, "Parça Bir") || !strings.Contains(plain, "0:45 / 3:05") {
				t.Fatalf("%s: missing expected track or time in view", tc.name)
			}
		})
	}
}

func TestMouseNavigationAndSidebarTabSwitch(t *testing.T) {
	m := &dashboard{
		ctx:    t.Context(),
		width:  120,
		height: 30,
		results: []youtube.Result{
			{ID: "aaaaaaaaaaa", Title: "Bir"},
			{ID: "bbbbbbbbbbb", Title: "İki"},
			{ID: "ccccccccccc", Title: "Üç"},
		},
	}

	// Wheel down moves cursor.
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m.cursor != 1 {
		t.Fatalf("wheel down cursor = %d, want 1", m.cursor)
	}
	// Wheel up moves cursor back.
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	if m.cursor != 0 {
		t.Fatalf("wheel up cursor = %d, want 0", m.cursor)
	}
	// Left click on row 2 in list selects index 2 (wide body starts at Y=2).
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 30, Y: 4})
	if m.cursor != 2 {
		t.Fatalf("row click cursor = %d, want 2", m.cursor)
	}
	// Left click on left sidebar row 6 (settingsTab) switches to settingsTab.
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 4, Y: 2 + settingsTab})
	if m.tab != settingsTab {
		t.Fatalf("sidebar click tab = %d, want %d", m.tab, settingsTab)
	}

	// Wide layout top header should not repeat all 7 tabs.
	wideHeader := ansi.Strip(strings.Split(m.View(), "\n")[0])
	if strings.Contains(wideHeader, "1 Ara") || strings.Contains(wideHeader, "2 Kütüphane") {
		t.Fatalf("wide header must not duplicate sidebar tabs: %q", wideHeader)
	}

	// Narrow layout hides sidebar and makes top header tabs clickable at Y=0.
	m.width, m.height, m.tab = 80, 24, searchTab
	_, spans := m.renderHeader(m.width, m.height)
	if len(spans) != len(dashboardTabNames()) {
		t.Fatalf("expected %d header tab spans in narrow layout, got %d", len(dashboardTabNames()), len(spans))
	}
	target := spans[libraryTab]
	_, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: target.start, Y: 0})
	if m.tab != libraryTab {
		t.Fatalf("narrow header click tab = %d, want %d", m.tab, libraryTab)
	}
}

func TestSettingsTabThemeCycleAndNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	th := ResolveTheme("dark", false)
	if !th.NoColor {
		t.Fatal("expected NO_COLOR env to enable NoColor mode")
	}

	m := &dashboard{
		ctx:     t.Context(),
		width:   80,
		height:  24,
		tab:     settingsTab,
		noColor: true,
		theme:   ResolveTheme("default", true),
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "No color (NO_COLOR)") || !strings.Contains(view, " > Theme") {
		t.Fatalf("expected accessible NO_COLOR settings view in English, got:\n%s", view)
	}

	// Pressing Enter on first settings row cycles theme.
	_ = m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if m.prefs.Theme != "dark" || m.activeTheme().Name != "dark" {
		t.Fatalf("expected theme to cycle to dark, got %q", m.prefs.Theme)
	}

	// Pressing Enter on second settings row switches language live to Turkish.
	m.cursor = 1
	_ = m.key(tea.KeyMsg{Type: tea.KeyEnter})
	if i18n.Current() != "tr" {
		t.Fatalf("expected language to switch to tr, got %q", i18n.Current())
	}
	trView := ansi.Strip(m.View())
	if !strings.Contains(trView, "Renksiz (NO_COLOR)") || !strings.Contains(trView, "Dil") {
		t.Fatalf("expected Turkish settings view after switching language, got:\n%s", trView)
	}

	// Context-sensitive help on settingsTab mentions settings.
	m.help = true
	helpView := ansi.Strip(m.View())
	if !strings.Contains(helpView, "Ayarlar sekmesi") && !strings.Contains(helpView, "Settings tab") {
		t.Fatalf("expected context-sensitive settings help, got:\n%s", helpView)
	}
}
