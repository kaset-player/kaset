package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/app"
)

func TestLibraryTabLocalFolderShortcuts(t *testing.T) {
	m := &dashboard{tab: libraryTab, width: 100, height: 30}

	// Pressing F opens the local folder prompt without blocking.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	if m.promptAction == nil || m.prompt != localFolderPrompt {
		t.Fatalf("expected localFolderPrompt, got prompt=%q action=%v", m.prompt, m.promptAction != nil)
	}
	// Cancel prompt with Esc.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.promptAction != nil {
		t.Fatal("expected Esc to clear promptAction")
	}

	// localScanMsg updates status with summary counts.
	m.Update(localScanMsg{summary: app.LocalScanSummary{Folders: 1, Added: 3, Updated: 1, Skipped: 4, Missing: 0}})
	if !strings.Contains(m.status, "3 yeni") || !strings.Contains(m.status, "4 atlandı") {
		t.Fatalf("unexpected localScanMsg status: %q", m.status)
	}
}
