package main

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// petugasBaseline is the Petugas button box recorded before the footer gap
// was added. Its position must not shift: only the space above it grows.
var petugasBaseline = map[string]ui.Rect{
	"1920x1080":      {X: 1406.4375, Y: 1008, W: 113.5625, H: 44},
	"1280x1024":      {X: 1086.4375, Y: 952, W: 113.5625, H: 44},
	"1024x768":       {X: 870.4375, Y: 700, W: 113.5625, H: 44},
	"819x614-125pct": {X: 665.4375, Y: 562, W: 113.5625, H: 44},
	"683x512-150pct": {X: 529.4375, Y: 460, W: 113.5625, H: 44},
}

type petugasGapCase struct {
	name      string
	screen    screen
	nilResult bool
	buttons   []string
}

func petugasGapCases() []petugasGapCase {
	return []petugasGapCase{
		{
			name:    "home",
			screen:  screenHome,
			buttons: []string{"Punya Nomor RM / NIK / BPJS", "Pasien Baru"},
		},
		{
			name:    "identify",
			screen:  screenIdentify,
			buttons: []string{"Batal", "Cari"},
		},
		{
			name:    "confirm",
			screen:  screenConfirm,
			buttons: []string{"Batal", "Bukan Saya", "Ya, Ini Saya"},
		},
		{
			name:    "poli",
			screen:  screenPoli,
			buttons: []string{"Batal", "Kembali"},
		},
		{
			name:    "doctor",
			screen:  screenDoctor,
			buttons: []string{"Batal", "Ganti Poli"},
		},
		{
			name:    "summary",
			screen:  screenSummary,
			buttons: []string{"Batal", "Kembali", "Ambil Nomor Antrian"},
		},
		{
			name:    "ticket",
			screen:  screenTicket,
			buttons: []string{"Selesai (10)"},
		},
		{
			name:      "ticket-kosong",
			screen:    screenTicket,
			nilResult: true,
			buttons:   []string{"Kembali"},
		},
	}
}

func rectNear(a, b ui.Rect) bool {
	return abs(a.X-b.X) <= layoutTolerance &&
		abs(a.Y-b.Y) <= layoutTolerance &&
		abs(a.W-b.W) <= layoutTolerance &&
		abs(a.H-b.H) <= layoutTolerance
}

// The Petugas button must keep at least 24px clearance from every primary or
// action button on every screen, at every target size, and it must not move.
func TestPetugasGapAndPosition(t *testing.T) {
	for _, sz := range targetScreenSizes {
		s := sz
		t.Run(s.name, func(t *testing.T) {
			want, ok := petugasBaseline[s.name]
			if !ok {
				t.Fatalf("no Petugas baseline for %s", s.name)
			}
			for _, c := range petugasGapCases() {
				t.Run(c.name, func(t *testing.T) {
					a := layoutFixture(c.screen)
					if c.nilResult {
						a.result = nil
					}
					tt := ui.NewTester(a.view, s.w, s.h)
					tt.Frame()

					petugasInfo, ok := tt.Access("Petugas")
					if !ok {
						t.Fatalf("Petugas button is missing, texts: %q", tt.Texts())
					}
					petugas := petugasInfo.Bounds
					if !rectNear(petugas, want) {
						t.Errorf("Petugas moved at %dx%d on %s: got %+v, want %+v",
							s.w, s.h, c.name, petugas, want)
					}
					for _, label := range c.buttons {
						btnInfo, ok := tt.Access(label)
						if !ok {
							t.Fatalf("action button %q is missing at %dx%d, texts: %q",
								label, s.w, s.h, tt.Texts())
						}
						r := btnInfo.Bounds
						if overlap(r, petugas) {
							t.Errorf("%q %+v overlaps Petugas %+v at %dx%d",
								label, r, petugas, s.w, s.h)
						}
						gap := petugas.Y - (r.Y + r.H)
						if gap < minFooterGap-layoutTolerance {
							t.Errorf("%q is only %.1fpx above Petugas at %dx%d (want at least %.0fpx): button %+v, Petugas %+v",
								label, gap, s.w, s.h, minFooterGap, r, petugas)
						}
					}
				})
			}
		})
	}
}

func TestPetugasGapCasesAreComplete(t *testing.T) {
	// Guard the table above against silently dropping a screen.
	seen := map[screen]bool{}
	for _, c := range petugasGapCases() {
		seen[c.screen] = true
		if len(c.buttons) == 0 {
			t.Errorf("%s has no buttons checked", c.name)
		}
	}
	for _, sc := range []screen{
		screenHome, screenIdentify, screenConfirm, screenPoli,
		screenDoctor, screenSummary, screenTicket,
	} {
		if !seen[sc] {
			t.Errorf("%s is missing from the Petugas gap cases", fmt.Sprint(sc))
		}
	}
}
