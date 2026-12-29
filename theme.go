package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// Theme names accepted by config.json. Unknown names fall back to the
// default, so an older or mistyped config never stops the kiosk.
const (
	themeLotusBright = "lotus-terang"
	themeLotus       = "lotus"
	defaultThemeName = themeLotusBright
)

// palette is one kiosk color set. The hex background is kept beside the
// ui.Theme so the window's first-paint color matches the page exactly.
type palette struct {
	name          string
	backgroundHex string

	background     ui.Color
	surface        ui.Color
	surfaceHover   ui.Color
	surfacePressed ui.Color
	border         ui.Color
	text           ui.Color
	textMuted      ui.Color
	accent         ui.Color
	accentHover    ui.Color
	accentPressed  ui.Color
	accentText     ui.Color
	danger         ui.Color
	warning        ui.Color
	success        ui.Color
	selection      ui.Color
	focus          ui.Color
	scrollbar      ui.Color
}

// lotusBrightPalette keeps the warm Kanagawa Lotus family, but moves the
// background toward a light cream and darkens text, controls, and status
// colors until every pair used for text is at least 7:1.
var lotusBrightPalette = palette{
	name:          themeLotusBright,
	backgroundHex: "#fffbe8",

	background:     ui.Hex("#fffbe8"),
	surface:        ui.Hex("#f6efc9"),
	surfaceHover:   ui.Hex("#f0e7be"),
	surfacePressed: ui.Hex("#ebe1b3"),
	border:         ui.Hex("#8a8575"),
	text:           ui.Hex("#2f2f4a"),
	textMuted:      ui.Hex("#45455a"),
	accent:         ui.Hex("#4a4590"),
	accentHover:    ui.Hex("#3f4785"),
	accentPressed:  ui.Hex("#34306e"),
	accentText:     ui.Hex("#ffffff"),
	danger:         ui.Hex("#8a1c2b"),
	warning:        ui.Hex("#703e00"),
	success:        ui.Hex("#38521f"),
	selection:      ui.RGBA(74, 69, 144, 0.25),
	focus:          ui.RGBA(74, 69, 144, 0.80),
	scrollbar:      ui.RGBA(47, 47, 74, 0.35),
}

// lotusPalette is the previous look, kept as an option for comparison and
// rollback. Its status colors are dimmer than the current 7:1 target.
var lotusPalette = palette{
	name:          themeLotus,
	backgroundHex: "#f2ecbc",

	background:     ui.Hex("#f2ecbc"),
	surface:        ui.Hex("#e5ddb0"),
	surfaceHover:   ui.Hex("#ded5a6"),
	surfacePressed: ui.Hex("#d5cea3"),
	border:         ui.Hex("#716e61"),
	text:           ui.Hex("#43436c"),
	textMuted:      ui.Hex("#545464"),
	accent:         ui.Hex("#5d57a3"),
	accentHover:    ui.Hex("#4d699b"),
	accentPressed:  ui.Hex("#4a4590"),
	accentText:     ui.Hex("#ffffff"),
	danger:         ui.Hex("#c84053"),
	warning:        ui.Hex("#cc6d00"),
	success:        ui.Hex("#6f894e"),
	selection:      ui.RGBA(93, 87, 163, 0.25),
	focus:          ui.RGBA(67, 67, 108, 0.75),
	scrollbar:      ui.RGBA(67, 67, 108, 0.35),
}

var themePalettes = []palette{
	lotusBrightPalette,
	lotusPalette,
}

// themeNameOrDefault canonicalises a theme name from config.json.
func themeNameOrDefault(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range themePalettes {
		if p.name == name {
			return name
		}
	}
	return defaultThemeName
}

// paletteFor returns the palette for a theme name. Unknown names use the
// default palette, matching themeNameOrDefault.
func paletteFor(name string) palette {
	name = themeNameOrDefault(name)
	for _, p := range themePalettes {
		if p.name == name {
			return p
		}
	}
	return lotusBrightPalette
}

// themeFor builds a fresh ui.Theme. Widget metrics stay large for a touch
// screen: Spacing 8, FontSize 20, Radius 14, and a 4-DIP focus ring.
func themeFor(name string) *ui.Theme {
	p := paletteFor(name)
	t := ui.LightTheme()
	t.Background = p.background
	t.Surface = p.surface
	t.SurfaceHover = p.surfaceHover
	t.SurfacePressed = p.surfacePressed
	t.Border = p.border
	t.Text = p.text
	t.TextMuted = p.textMuted
	t.Accent = p.accent
	t.AccentHover = p.accentHover
	t.AccentPressed = p.accentPressed
	t.AccentText = p.accentText
	t.Danger = p.danger
	t.Warning = p.warning
	t.Success = p.success
	t.Selection = p.selection
	t.Focus = p.focus
	t.FocusRingWidth = 4
	t.FocusRingOffset = 2
	t.InactiveAccent = p.accent
	t.Radius = 14
	t.Spacing = 8
	t.FontSize = 20
	t.ScrollbarWidth = 14
	t.Scrollbar = p.scrollbar
	return t
}

// themeBackground is the window color shown before the first frame.
func themeBackground(name string) string {
	return paletteFor(name).backgroundHex
}
