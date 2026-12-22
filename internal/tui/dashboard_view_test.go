package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func TestDashboardLayout(t *testing.T) {
	track := youtube.Result{ID: "sample", Title: strings.Repeat("Long track title ", 8), Duration: 120}
	for _, lang := range []string{"en", "tr"} {
		i18n.Set(lang)
		for _, size := range []struct{ width, height int }{{80, 24}, {120, 35}, {38, 10}, {12, 3}} {
			m := dashboard{
				width: size.width, height: size.height,
				results: []youtube.Result{track}, current: track, volume: 70, position: 30,
				cover: strings.Repeat("▀", 16),
			}
			lines := strings.Split(m.View(), "\n")
			if len(lines) > m.height {
				t.Fatalf("%s %dx%d: %d lines", lang, m.width, m.height, len(lines))
			}
			for _, line := range lines {
				if n := ansi.StringWidth(line); n > m.width {
					t.Fatalf("%s %dx%d: line is %d cells wide", lang, m.width, m.height, n)
				}
			}
			view := ansi.Strip(m.View())
			if m.width >= 60 && (!strings.Contains(view, "▀") || !strings.Contains(view, "0:30 / 2:00")) {
				t.Fatalf("%s %dx%d: missing cover or elapsed time", lang, m.width, m.height)
			}
			if m.width < 60 && strings.Contains(view, "▀") {
				t.Fatalf("%s %dx%d: cover should be hidden", lang, m.width, m.height)
			}
		}
	}
	t.Cleanup(func() { i18n.Set("auto") })
}

func TestDashboardHelpDisplaysPlaylistShortcuts(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	m := dashboard{width: 80, height: 24, help: true}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Keyboard shortcuts") || !strings.Contains(view, "o  Toggle offline") {
		t.Fatal("help is missing keyboard shortcuts")
	}
}

func TestDashboardKeepsShortcutsAboveStatusAndPrompts(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	addedStatus := i18n.T("tui.room_added")
	roomName := i18n.T("tui.room_name_prompt")
	for _, tc := range []struct {
		name, shortcut, status string
		model                  dashboard
	}{
		{
			name: "main status", shortcut: "Enter Play", status: "Download finished",
			model: dashboard{status: "Download finished"},
		},
		{
			name: "room status", shortcut: "c Create room", status: addedStatus,
			model: dashboard{tab: roomTab, room: listeningRoom{server: "https://example.org", status: addedStatus}},
		},
		{
			name: "room prompt", shortcut: "c Create room", status: roomName,
			model: dashboard{
				tab: roomTab, room: listeningRoom{server: "https://example.org"},
				prompt: roomName, promptAction: func(string) tea.Cmd { return nil },
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, height := range []int{3, 24} {
				m := tc.model
				m.width, m.height = 100, height
				lines := strings.Split(ansi.Strip(m.View()), "\n")
				footer := lines[len(lines)-3:]
				if !strings.Contains(footer[0], tc.shortcut) || !strings.Contains(footer[1], tc.status) ||
					!strings.Contains(footer[2], "Nothing playing") {
					t.Fatalf("unexpected footer at height %d: %q", height, footer)
				}
			}
		})
	}
}
