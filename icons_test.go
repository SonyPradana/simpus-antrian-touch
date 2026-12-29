package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The mapping follows the service names the hospital server actually
// returns, including its inconsistent capitalisation. A future poli that
// matches none of the keywords still gets a neutral icon.
func TestPoliIconMapping(t *testing.T) {
	cases := []struct {
		nama string
		want *ui.SVG
	}{
		{"Klaster 3 Dewasa dan Lansia", iconKlaster3},
		{"Lintas Klaster Gigi", iconLintasGigi},
		{"Klaster 2 Ibu", iconKlaster2Ibu},
		{"klaster 2 Anak", iconKlaster2Anak},
		{"PKG ULTAH", iconPKG},
		{"Klaster 2 Remaja", iconKlaster2Remaja},
		{"Poli Umum", iconLayanan},
		{"", iconLayanan},
	}
	for _, tc := range cases {
		if got := poliIcon(tc.nama); got != tc.want {
			t.Errorf("poliIcon(%q) = %p, want %p", tc.nama, got, tc.want)
		}
	}
}

func TestPoliIconVariantsAreDistinct(t *testing.T) {
	variants := []*ui.SVG{
		iconKlaster2Ibu,
		iconKlaster2Anak,
		iconKlaster2Remaja,
		iconKlaster3,
		iconLintasGigi,
		iconPKG,
		iconLayanan,
	}
	seen := map[*ui.SVG]bool{}
	for _, icon := range variants {
		if icon == nil {
			t.Fatal("nil icon")
		}
		if seen[icon] {
			t.Fatalf("duplicate icon pointer %p", icon)
		}
		seen[icon] = true
	}
}
