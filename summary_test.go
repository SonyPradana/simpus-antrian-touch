package main

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

// summaryCardColumn returns a pixel column inside the card's left padding,
// clear of the rounded corner and of every text glyph.
func summaryCardColumn(w int) int {
	pageX := 40
	contentW := w - 2*pageX
	if contentW > 1120 {
		contentW = 1120
	}
	left := (w - contentW) / 2
	return left + 20
}

// surfaceRun returns the top and bottom scanlines of the longest contiguous
// run of the card's surface color down the given column. That column has no
// text, so the run is exactly the card's visible height; buttons lower on the
// page also use the surface color but are separated from the card by the
// background.
func surfaceRun(img *image.RGBA, surface ui.Color, x int) (top, bottom int) {
	h := img.Bounds().Dy()
	top, bottom = -1, -1
	runTop, best := -1, 0
	for y := 0; y <= h; y++ {
		match := false
		if y < h {
			p := img.RGBAAt(x, y)
			match = p.R == surface.R && p.G == surface.G && p.B == surface.B && p.A == surface.A
		}
		if match && runTop < 0 {
			runTop = y
		}
		if !match && runTop >= 0 {
			if y-runTop > best {
				best = y - runTop
				top, bottom = runTop, y-1
			}
			runTop = -1
		}
	}
	return top, bottom
}

func summarySectionGap(windowH int) float32 {
	switch {
	case windowH < 650:
		return 6
	case windowH < 700:
		return 12
	case windowH < 900:
		return 14
	default:
		return 16
	}
}

// The summary card must follow its rows, sit directly under the title, and
// leave the rest of the screen empty instead of stretching to the action bar.
func TestSummaryCardFollowsContent(t *testing.T) {
	normalH := float32(5*60 + 4*16 + 2*24)
	shortH := float32(5*56 + 4*8 + 2*24)
	cases := []struct {
		name        string
		w, h        int
		wantH       float32
		row, gap    float32
		checkHeight bool
	}{
		{"1920x1080", 1920, 1080, normalH, 60, 16, true},
		{"1280x1024", 1280, 1024, normalH, 60, 16, true},
		{"1024x768", 1024, 768, normalH, 60, 16, true},
		{"819x614-125pct", 819, 614, shortH, 56, 8, true},
		{"683x512-150pct", 683, 512, shortH, 56, 8, false},
	}
	surface := paletteFor(themeLotusBright).surface
	labels := []string{"Nama", "No. RM", "Poli", "Dokter", "Jaminan"}

	for _, c := range cases {
		a := layoutFixture(screenSummary)
		tt := ui.NewTester(a.view, c.w, c.h)
		tt.Frame()

		title, ok := tt.Access("Periksa kembali")
		if !ok {
			t.Fatalf("%s: summary title is missing", c.name)
		}
		scroll, ok := tt.AccessByRole(ui.RoleScroll, "")
		if !ok {
			t.Fatalf("%s: scroll viewport is missing", c.name)
		}
		top, bottom := surfaceRun(tt.Image(), surface, summaryCardColumn(c.w))
		if top < 0 {
			t.Fatalf("%s: summary card surface not found", c.name)
		}
		cardH := float32(bottom-top) + 1

		wantTop := title.Bounds.Y + title.Bounds.H + summarySectionGap(c.h)
		if abs(float32(top)-wantTop) > 1.5 {
			t.Errorf("%s: card top %.1f, want %.1f directly under the title", c.name, float32(top), wantTop)
		}
		if c.checkHeight {
			if abs(cardH-c.wantH) > 2 {
				t.Errorf("%s: card height %.1f, want %.1f from its 5 rows", c.name, cardH, c.wantH)
			}
			if float32(bottom) >= scroll.Bounds.Y+scroll.Bounds.H {
				t.Errorf("%s: card bottom y=%d overlaps the action bar; viewport ends at %.1f",
					c.name, bottom, scroll.Bounds.Y+scroll.Bounds.H)
			}
			if c.w >= 1024 {
				empty := scroll.Bounds.Y + scroll.Bounds.H - float32(bottom+1)
				if empty < 24 {
					t.Errorf("%s: only %.1fpx empty below the card; it must not stretch to fill the screen",
						c.name, empty)
				}
			}
			prev := float32(0)
			for i, label := range labels {
				info, ok := tt.Access(label)
				if !ok {
					t.Fatalf("%s: summary row %q is missing", c.name, label)
				}
				center := info.Bounds.Y + info.Bounds.H/2
				if i > 0 {
					if got := center - prev; abs(got-(c.row+c.gap)) > 1 {
						t.Errorf("%s: row pitch %.1f between rows, want %.0f (row %.0f + gap %.0f)",
							c.name, got, c.row+c.gap, c.row, c.gap)
					}
				}
				prev = center
			}
		}
	}

	// Fewer rows mean a shorter card: height comes from the content, not from
	// a fixed slot filling the viewport.
	a := layoutFixture(screenSummary)
	a.lookupRes = nil
	tt := ui.NewTester(a.view, 1280, 1024)
	tt.Frame()
	top, bottom := surfaceRun(tt.Image(), surface, summaryCardColumn(1280))
	if top < 0 {
		t.Fatal("two-row summary card surface not found")
	}
	want := float32(2*60 + 1*16 + 2*24)
	if got := float32(bottom-top) + 1; abs(got-want) > 2 {
		t.Errorf("two-row summary card height %.1f, want %.1f", got, want)
	}
}

// Labels and values keep the requested type scale: label 20, value 28, and
// Poli/Dokter values 32 (bold). Line heights are proportional to font size.
func TestSummaryTypeScale(t *testing.T) {
	a := layoutFixture(screenSummary)
	tt := ui.NewTester(a.view, 1280, 1024)
	tt.Frame()

	label, ok := tt.Find("Nama")
	if !ok {
		t.Fatal("label Nama not found")
	}
	value, ok := tt.Find("Pasien Contoh")
	if !ok {
		t.Fatal("regular value not found")
	}
	emph, ok := tt.Find("Klaster 3 Dewasa dan Lansia")
	if !ok {
		t.Fatal("emphasized Poli value not found")
	}
	if got, want := label.H/value.H, float32(20)/28; abs(got-want) > 0.02 {
		t.Errorf("label/value type ratio %.3f, want %.3f (20/28)", got, want)
	}
	if got, want := emph.H/value.H, float32(32)/28; abs(got-want) > 0.02 {
		t.Errorf("Poli/regular value type ratio %.3f, want %.3f (32/28)", got, want)
	}
}
