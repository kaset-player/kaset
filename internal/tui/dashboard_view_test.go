package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/kaset-player/kaset/internal/youtube"
)

func TestDashboardLayout(t *testing.T) {
	track := youtube.Result{ID: "sample", Title: strings.Repeat("Uzun şarkı adı ", 8), Duration: 120}
	for _, size := range []struct{ width, height int }{{80, 24}, {120, 35}, {38, 10}, {12, 3}} {
		m := dashboard{
			width: size.width, height: size.height,
			results: []youtube.Result{track}, current: track, volume: 70, position: 30,
			cover: strings.Repeat("▀", 16),
		}
		lines := strings.Split(m.View(), "\n")
		if len(lines) > m.height {
			t.Fatalf("%dx%d: %d lines", m.width, m.height, len(lines))
		}
		for _, line := range lines {
			if n := ansi.StringWidth(line); n > m.width {
				t.Fatalf("%dx%d: line is %d cells wide", m.width, m.height, n)
			}
		}
		view := ansi.Strip(m.View())
		if m.width >= 60 && (!strings.Contains(view, "▀") || !strings.Contains(view, "0:30 / 2:00")) {
			t.Fatalf("%dx%d: missing cover or elapsed time", m.width, m.height)
		}
		if m.width < 60 && strings.Contains(view, "▀") {
			t.Fatalf("%dx%d: cover should be hidden", m.width, m.height)
		}
	}
}

func TestDashboardHelpDisplaysPlaylistShortcuts(t *testing.T) {
	m := dashboard{width: 80, height: 24, help: true}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Klavye kısayolları") || !strings.Contains(view, "o  Offline yap") {
		t.Fatal("help is missing keyboard shortcuts")
	}
}

func TestDashboardKeepsShortcutsAboveStatusAndPrompts(t *testing.T) {
	for _, tc := range []struct {
		name, shortcut, status string
		model                  dashboard
	}{
		{
			name: "main status", shortcut: "Enter Çal", status: "İndirme tamamlandı",
			model: dashboard{status: "İndirme tamamlandı"},
		},
		{
			name: "room status", shortcut: "c Oda oluştur", status: roomAdded,
			model: dashboard{tab: roomTab, room: listeningRoom{server: "https://example.org", status: roomAdded}},
		},
		{
			name: "room prompt", shortcut: "c Oda oluştur", status: roomNamePrompt,
			model: dashboard{
				tab: roomTab, room: listeningRoom{server: "https://example.org"},
				prompt: roomNamePrompt, promptAction: func(string) tea.Cmd { return nil },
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
					!strings.Contains(footer[2], "Çalan şarkı yok") {
					t.Fatalf("unexpected footer at height %d: %q", height, footer)
				}
			}
		})
	}
}
