package tui

import (
	"os"

	"github.com/charmbracelet/lipgloss"
)

// Theme holds the active TUI styles and accessibility flags.
type Theme struct {
	Name     string
	NoColor  bool
	Accent   lipgloss.Style
	Muted    lipgloss.Style
	Selected lipgloss.Style
	Border   lipgloss.Style
}

// AvailableThemes lists the built-in theme identifiers.
var AvailableThemes = []string{"default", "dark", "light", "high-contrast"}

// ResolveTheme builds styles for name, disabling colors when noColor or NO_COLOR is set.
func ResolveTheme(name string, noColor bool) Theme {
	if !noColor && os.Getenv("NO_COLOR") != "" {
		noColor = true
	}
	if name == "" {
		name = "default"
	}
	if noColor {
		return Theme{
			Name:     name,
			NoColor:  true,
			Accent:   lipgloss.NewStyle().Bold(true),
			Muted:    lipgloss.NewStyle(),
			Selected: lipgloss.NewStyle().Bold(true).Underline(true),
			Border:   lipgloss.NewStyle(),
		}
	}
	switch name {
	case "dark":
		return Theme{
			Name:     "dark",
			Accent:   lipgloss.NewStyle().Foreground(lipgloss.Color("117")).Bold(true),
			Muted:    lipgloss.NewStyle().Foreground(lipgloss.Color("245")),
			Selected: lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Background(lipgloss.Color("24")).Bold(true),
			Border:   lipgloss.NewStyle().Foreground(lipgloss.Color("238")),
		}
	case "light":
		return Theme{
			Name:     "light",
			Accent:   lipgloss.NewStyle().Foreground(lipgloss.Color("24")).Bold(true),
			Muted:    lipgloss.NewStyle().Foreground(lipgloss.Color("240")),
			Selected: lipgloss.NewStyle().Foreground(lipgloss.Color("17")).Background(lipgloss.Color("153")).Bold(true),
			Border:   lipgloss.NewStyle().Foreground(lipgloss.Color("250")),
		}
	case "high-contrast":
		return Theme{
			Name:     "high-contrast",
			Accent:   lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Bold(true).Underline(true),
			Muted:    lipgloss.NewStyle().Foreground(lipgloss.Color("7")),
			Selected: lipgloss.NewStyle().Foreground(lipgloss.Color("0")).Background(lipgloss.Color("15")).Bold(true),
			Border:   lipgloss.NewStyle().Foreground(lipgloss.Color("15")),
		}
	default:
		return Theme{
			Name:     "default",
			Accent:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "24", Dark: "117"}).Bold(true),
			Muted:    lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "240", Dark: "248"}),
			Selected: lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "17", Dark: "231"}).Background(lipgloss.AdaptiveColor{Light: "153", Dark: "24"}).Bold(true),
			Border:   lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "250", Dark: "240"}),
		}
	}
}

func (m *dashboard) activeTheme() Theme {
	if m.theme.Name == "" {
		return ResolveTheme(m.prefs.Theme, m.noColor)
	}
	return m.theme
}
