package main

import (
	"embed"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Icons are line drawings embedded in the executable, so an installed kiosk
// needs no asset folder beside it. Each SVG is parsed once at startup;
// ui.Icon redraws the parsed shapes every frame.
//
//go:embed assets/icons/*.svg
var iconFiles embed.FS

func mustIcon(name string) *ui.SVG {
	data, err := iconFiles.ReadFile("assets/icons/" + name + ".svg")
	if err != nil {
		panic("icon " + name + ": " + err.Error())
	}
	return ui.MustParseSVG(data)
}

var (
	iconKlaster2Ibu    = mustIcon("klaster2-ibu")
	iconKlaster2Anak   = mustIcon("klaster2-anak")
	iconKlaster2Remaja = mustIcon("klaster2-remaja")
	iconKlaster3       = mustIcon("klaster3-dewasa-lansia")
	iconLintasGigi     = mustIcon("lintas-gigi")
	iconPKG            = mustIcon("pkg-ultah")
	iconLayanan        = mustIcon("layanan")
)

// poliIcon picks the cluster marker from the service name the server
// returned. Matching is by keyword and case-insensitive: the server
// capitalises names inconsistently, and a new poli must still open with a
// neutral icon instead of failing. This only chooses a drawing; it never
// changes the poli ID, order, or what is sent when the patient chooses.
func poliIcon(nama string) *ui.SVG {
	n := strings.ToLower(nama)
	switch {
	case strings.Contains(n, "gigi"):
		return iconLintasGigi
	case strings.Contains(n, "pkg"):
		return iconPKG
	case strings.Contains(n, "ibu") || strings.Contains(n, "hamil"):
		return iconKlaster2Ibu
	case strings.Contains(n, "remaja"):
		return iconKlaster2Remaja
	case strings.Contains(n, "anak"):
		return iconKlaster2Anak
	case strings.Contains(n, "lansia") || strings.Contains(n, "dewasa"):
		return iconKlaster3
	default:
		return iconLayanan
	}
}
