package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// contrast is the WCAG 2 ratio between two opaque colors.
func contrast(a, b ui.Color) float64 {
	l1, l2 := luminance(a), luminance(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

// blend draws fg at alpha over an opaque bg.
func blend(fg, bg ui.Color, alpha float64) ui.Color {
	mix := func(f, b uint8) uint8 {
		return uint8(math.Round(float64(f)*alpha + float64(b)*(1-alpha)))
	}
	return ui.RGB(mix(fg.R, bg.R), mix(fg.G, bg.G), mix(fg.B, bg.B))
}

func luminance(c ui.Color) float64 {
	channel := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(c.R) + 0.7152*channel(c.G) + 0.0722*channel(c.B)
}

// The kiosk must stay readable for elderly patients: every pair the screens
// actually use for text is at least 7:1. A new palette is only ready when this
// test passes unchanged.
func TestDefaultThemeMeetsContrastTarget(t *testing.T) {
	p := paletteFor(defaultThemeName)
	pairs := []struct {
		name string
		fg   ui.Color
		bg   ui.Color
	}{
		{"text on background", p.text, p.background},
		{"text on surface", p.text, p.surface},
		{"muted on background", p.textMuted, p.background},
		{"muted on surface", p.textMuted, p.surface},
		{"action text on accent", p.accentText, p.accent},
		{"danger on background", p.danger, p.background},
		{"danger on surface", p.danger, p.surface},
		{"danger on error tint", p.danger, blend(p.danger, p.background, 0.12)},
		{"warning on background", p.warning, p.background},
		{"warning on surface", p.warning, p.surface},
		{"success on background", p.success, p.background},
		{"success on surface", p.success, p.surface},
	}
	for _, pair := range pairs {
		if got := contrast(pair.fg, pair.bg); got < 7 {
			t.Errorf("%s: %.2f:1, want at least 7:1", pair.name, got)
		}
	}
}

// A theme name comes from config.json, so it can be empty, mixed case, or
// mistyped. None of those may stop the kiosk; each falls back to the default.
func TestThemeNameFallsBackToDefault(t *testing.T) {
	for _, name := range []string{"", "  ", "tidak-ada", "LOTUS-TERANG", " Lotus-Terang "} {
		if got := themeNameOrDefault(name); got != themeLotusBright {
			t.Errorf("themeNameOrDefault(%q) = %q, want %q", name, got, themeLotusBright)
		}
	}
	if got := themeNameOrDefault(themeLotus); got != themeLotus {
		t.Errorf("themeNameOrDefault(%q) = %q, want the legacy palette", themeLotus, got)
	}
}

// Config normalization is the one place a theme name becomes canonical, so
// screens and the window always agree.
func TestConfigThemeIsCanonical(t *testing.T) {
	cfg := &Config{Theme: " Lotus "}
	cfg.normalize()
	if cfg.Theme != themeLotus {
		t.Errorf("normalized theme %q, want %q", cfg.Theme, themeLotus)
	}

	cfg = &Config{Theme: "tidak-ada"}
	cfg.normalize()
	if cfg.Theme != themeLotusBright {
		t.Errorf("unknown theme normalized to %q, want %q", cfg.Theme, themeLotusBright)
	}
}

// The window paints its first frame from themeBackground, before the ui.Theme
// exists. It must match the page color chosen by themeFor.
func TestThemeBackgroundMatchesPage(t *testing.T) {
	for _, name := range []string{themeLotusBright, themeLotus, "unknown"} {
		want := ui.Hex(themeBackground(name))
		if got := themeFor(name).Background; got != want {
			t.Errorf("%s: window background %v, page background %v", name, want, got)
		}
	}
}
