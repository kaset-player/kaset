package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

func TestLibraryTabLocalFolderShortcuts(t *testing.T) {
	i18n.Set("en")
	t.Cleanup(func() { i18n.Set("auto") })
	m := &dashboard{tab: libraryTab, width: 100, height: 30}

	// Pressing F opens the local folder prompt without blocking.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'F'}})
	if m.promptAction == nil || m.prompt != i18n.T("tui.local_folder_prompt") {
		t.Fatalf("expected local folder prompt, got prompt=%q action=%v", m.prompt, m.promptAction != nil)
	}
	// Cancel prompt with Esc.
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.promptAction != nil {
		t.Fatal("expected Esc to clear promptAction")
	}

	// localScanMsg updates status with summary counts.
	m.Update(localScanMsg{summary: app.LocalScanSummary{Folders: 1, Added: 3, Updated: 1, Skipped: 4, Missing: 0}})
	if !strings.Contains(m.status, "3 added") || !strings.Contains(m.status, "4 skipped") {
		t.Fatalf("unexpected localScanMsg status: %q", m.status)
	}
}
