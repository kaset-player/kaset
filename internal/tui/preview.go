// Package tui provides kaset's terminal interface.
package tui

import (
	"context"
	"fmt"
	"image"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
)

type thumbnailMsg struct {
	image image.Image
	err   error
}

type frameMsg struct {
	revision int
	text     string
	err      error
}

type sixelMsg struct{}

type preview struct {
	ctx      context.Context
	service  *app.Service
	source   string
	screen   *previewScreen
	mode     string
	image    image.Image
	width    int
	height   int
	revision int
	text     string
	err      error
}

// PreviewThumbnail opens the interactive thumbnail prototype.
func PreviewThumbnail(ctx context.Context, service *app.Service, source, mode string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	probe := false
	if mode == "auto" {
		switch {
		case os.Getenv("TMUX") != "":
			mode = "symbols"
		case os.Getenv("KITTY_WINDOW_ID") != "", os.Getenv("TERM") == "xterm-kitty", os.Getenv("TERM_PROGRAM") == "WezTerm":
			mode = "kitty"
		default:
			mode = "symbols"
			probe = true
		}
	}
	screen := &previewScreen{File: os.Stdout, probe: probe}
	model := preview{ctx: ctx, service: service, source: source, mode: mode, screen: screen}
	input := &previewInput{File: os.Stdin}
	program := tea.NewProgram(model, tea.WithContext(ctx), tea.WithAltScreen(), tea.WithOutput(screen), tea.WithInput(input))
	if probe {
		input.onSixel = func() { program.Send(sixelMsg{}) }
	}
	final, err := program.Run()
	if err != nil {
		return err
	}
	return final.(preview).err
}

func (m preview) Init() tea.Cmd {
	return func() tea.Msg {
		img, err := m.service.Thumbnail(m.ctx, m.source)
		return thumbnailMsg{image: img, err: err}
	}
}

func (m preview) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m.refresh()
	case sixelMsg:
		m.mode = "sixel"
		return m.refresh()
	case thumbnailMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, tea.Quit
		}
		m.image = msg.image
		return m.refresh()
	case frameMsg:
		if msg.revision != m.revision {
			return m, nil
		}
		if msg.err != nil {
			m.err = msg.err
			return m, tea.Quit
		}
		m.revision++
		if m.mode == "symbols" {
			m.text = msg.text
			m.screen.setOverlay(m.revision, "", "")
		} else {
			m.screen.setOverlay(m.revision, m.mode, msg.text)
		}
	}
	return m, nil
}

func (m preview) refresh() (tea.Model, tea.Cmd) {
	m.revision++
	m.text = ""
	m.screen.setOverlay(m.revision, "", "")
	if m.image == nil || m.width < 2 || m.height < 5 {
		return m, nil
	}
	return m, func() tea.Msg {
		cellWidth, cellHeight := cellSize(m.screen.Fd())
		side := min(128, (m.width-1)*cellWidth, (m.height-4)*cellHeight)
		cols, rows := max(1, side/cellWidth), max(1, side/cellHeight)
		text, err := renderThumbnail(m.image, m.mode, cols, rows, cellWidth, cellHeight)
		return frameMsg{revision: m.revision, text: text, err: err}
	}
}

func (m preview) View() string {
	marker := fmt.Sprintf("\x1b[0;0;0;%dm", m.revision)
	if m.height > 0 && m.height < 5 {
		return marker + i18n.T("tui.preview_help")
	}
	text := m.text
	if m.image == nil {
		text = i18n.T("tui.preview_loading")
	}
	return marker + i18n.T("tui.preview_title") + "\n" + i18n.T("tui.preview_help") + "\n\n" + text
}
