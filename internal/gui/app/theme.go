// Package guiapp manages the Fyne desktop application lifecycle, theme, window state, and startup guards.
package guiapp

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

var (
	accentDark  = color.NRGBA{R: 56, G: 189, B: 248, A: 255} // Sky 400
	accentLight = color.NRGBA{R: 2, G: 132, B: 199, A: 255}  // Sky 600
	focusDark   = color.NRGBA{R: 56, G: 189, B: 248, A: 72}
	focusLight  = color.NRGBA{R: 2, G: 132, B: 199, A: 56}
)

// KasetTheme implements fyne.Theme with light, dark, and follow-system modes using one accent color.
type KasetTheme struct {
	Mode string // "default" (system), "dark", "light", "high-contrast"
}

// NewTheme returns a KasetTheme configured for mode ("default", "dark", "light", "high-contrast").
func NewTheme(mode string) *KasetTheme {
	return &KasetTheme{Mode: mode}
}

func (t *KasetTheme) effectiveVariant(system fyne.ThemeVariant) fyne.ThemeVariant {
	switch t.Mode {
	case "dark", "high-contrast":
		return theme.VariantDark
	case "light":
		return theme.VariantLight
	default:
		return system
	}
}

// Color resolves semantic Fyne theme colors using one accent palette and no per-screen hard-coded colors.
func (t *KasetTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	v := t.effectiveVariant(variant)
	isDark := v == theme.VariantDark
	switch name {
	case theme.ColorNamePrimary, theme.ColorNameHyperlink:
		if isDark {
			return accentDark
		}
		return accentLight
	case theme.ColorNameFocus, theme.ColorNameSelection:
		if isDark {
			return focusDark
		}
		return focusLight
	case theme.ColorNameBackground:
		if t.Mode == "high-contrast" {
			return color.NRGBA{R: 10, G: 12, B: 16, A: 255}
		}
	}
	return theme.DefaultTheme().Color(name, v)
}

// Font delegates to the standard Fyne vector font set (full Unicode + Turkish glyph coverage).
func (t *KasetTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

// Icon delegates to the standard Fyne icon set.
func (t *KasetTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

// Size delegates to the standard Fyne sizing metrics.
func (t *KasetTheme) Size(name fyne.ThemeSizeName) float32 {
	return theme.DefaultTheme().Size(name)
}
