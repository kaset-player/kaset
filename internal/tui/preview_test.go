package tui

import (
	"image"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestPreviewDiscardsFrameFromBeforeResize(t *testing.T) {
	m := preview{
		image: image.NewRGBA(image.Rect(0, 0, 16, 16)),
		mode:  "symbols", screen: &previewScreen{},
	}
	first, renderFirst := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	second, renderSecond := first.Update(tea.WindowSizeMsg{Width: 12, Height: 8})
	stale, _ := second.Update(renderFirst())
	if strings.Contains(stale.View(), "▀") {
		t.Fatal("a frame built for the previous size was displayed")
	}
	current, _ := stale.Update(renderSecond())
	lines := strings.Split(current.View(), "\n")
	if len(lines) != 7 || !strings.Contains(lines[3], "▀") {
		t.Fatalf("expected four image rows after resize, got %d total rows", len(lines))
	}
}

func TestPreviewClearsKittyBeforeRedrawAndExit(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "terminal-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	screen := &previewScreen{File: file}
	screen.setOverlay(1, "kitty", "first-image")
	if _, err := screen.WriteString("\x1b[0;0;0;1mfirst-frame"); err != nil {
		t.Fatal(err)
	}
	screen.setOverlay(2, "kitty", "second-image")
	if _, err := screen.WriteString("\x1b[0;0;0;2msecond-frame"); err != nil {
		t.Fatal(err)
	}
	if _, err := screen.WriteString(exitAltScreen); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	want := "first-frame" + saveCursor + imageOrigin + eraseBelow + "first-image" + restoreCursor +
		"second-frame" + deleteKitty + saveCursor + imageOrigin + eraseBelow + "second-image" + restoreCursor +
		deleteKitty + exitAltScreen
	if string(output) != want {
		t.Fatalf("unexpected output: %q", output)
	}
}
