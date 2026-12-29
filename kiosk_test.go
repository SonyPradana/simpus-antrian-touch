package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A full-screen kiosk uses a normal Windows frame, but locks the controls that
// could let a patient out of the app.
func TestKioskOptionsLockTheWindow(t *testing.T) {
	opts := kioskOptions(&Config{}, func(*ui.Context) {})

	if !opts.AlwaysOnTop {
		t.Error("AlwaysOnTop is off: another window can cover the kiosk")
	}
	if opts.Frameless {
		t.Error("Frameless is on: SetFullScreen needs a normal Windows frame to recover")
	}
	if !opts.FullScreen {
		t.Error("FullScreen is off: the kiosk does not fill the screen")
	}
	if !opts.DisableMinimize || !opts.DisableMaximize {
		t.Error("minimize/maximize buttons are still enabled")
	}
	if !opts.DisableClose {
		t.Error("DisableClose is off; the native X is only guarded by OnClose in main()")
	}
	if !opts.DisableResize || !opts.DisableMove {
		t.Error("the window can still be moved or resized")
	}
	if !opts.DisableFullScreen {
		t.Error("DisableFullScreen is off: F11 can leave full screen")
	}
	if !opts.SkipTaskbar {
		t.Error("the kiosk still shows up in the taskbar")
	}
}

// The first frame is painted before the view can set a theme, so the window
// color must come from the same palette registry as the screens.
func TestKioskBackgroundFollowsTheme(t *testing.T) {
	for _, name := range []string{"", themeLotusBright, themeLotus} {
		opts := kioskOptions(&Config{Theme: name}, func(*ui.Context) {})
		if opts.BackgroundColor != themeBackground(name) {
			t.Errorf("theme %q: window background %q, want %q",
				name, opts.BackgroundColor, themeBackground(name))
		}
	}
}

// windowed: true uses a normal window so development is not held hostage.
func TestWindowedOptionForDevelopment(t *testing.T) {
	opts := kioskOptions(&Config{Windowed: true}, func(*ui.Context) {})

	if opts.FullScreen || opts.Frameless || opts.DisableClose || opts.AlwaysOnTop {
		t.Errorf("windowed still locks the window: %+v", opts)
	}
	if opts.Width != 1024 || opts.Height != 768 {
		t.Errorf("size %dx%d, want 1024x768", opts.Width, opts.Height)
	}
}

// Display mode is translated into window locks in one place. If full mode does
// not lock, patients can get out on their own; if window mode does not unlock,
// staff cannot move a window they already shrank.
func TestWindowLockFor(t *testing.T) {
	full := windowLockFor(true)
	if !full.fullscreen || !full.alwaysOnTop || !full.skipTaskbar {
		t.Errorf("full mode is not locked: %+v", full)
	}
	if full.resizable || full.movable || full.minimizable || full.maximizable || full.closable {
		t.Errorf("full mode leaves an escape route: %+v", full)
	}

	win := windowLockFor(false)
	if win.fullscreen || win.alwaysOnTop || win.skipTaskbar {
		t.Errorf("window mode still covers the screen: %+v", win)
	}
	if !win.resizable || !win.movable || !win.minimizable || !win.maximizable {
		t.Errorf("window mode does not use normal controls: %+v", win)
	}
	if win.closable {
		t.Errorf("window mode allows close without the Petugas path: %+v", win)
	}
}

// An exit must always exist and be visible. The five-tap gesture on an
// invisible box was tried and failed: staff never found it.
func TestStaffButtonIsVisible(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	if !tt.HasText("Petugas") {
		t.Fatalf("Petugas button is not shown, texts: %q", tt.Texts())
	}
	clickAll(t, tt, "Petugas")
	if !a.staffOpen {
		t.Fatal("Petugas button did not open the dialog")
	}
}

// The Petugas button must not cover screen action buttons. The old gesture
// box (140x140 in the corner) covered "Ya, Ini Saya" — that is what made the
// kiosk unusable.
func TestStaffButtonDoesNotCoverActions(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3", "4", "5", "6", "Cari")
	if a.errMsg != "" {
		t.Fatalf("search failed: %q", a.errMsg)
	}

	staff, ok := tt.Find("Petugas")
	if !ok {
		t.Fatal("Petugas button is missing")
	}
	for _, name := range []string{"Ya, Ini Saya", "Bukan Saya"} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("button %q is missing", name)
		}
		if overlap(staff, r) {
			t.Errorf("Petugas button %+v overlaps %q %+v", staff, name, r)
		}
	}
}

// targetScreenSizes are the displays the kiosk must survive: a 1280x1024
// monitor, a 1024x768 monitor, and the effective sizes Windows hands the
// app when display scaling is 125% and 150% on the 1024x768 screen.
var targetScreenSizes = []struct {
	name string
	w, h int
}{
	{"1920x1080", 1920, 1080},
	{"1280x1024", 1280, 1024},
	{"1024x768", 1024, 768},
	{"819x614-125pct", 819, 614},
	{"683x512-150pct", 683, 512},
}

// sixTestPolis mirrors the real puskesmas list: the mock only has four short
// names, so the layout tests use six long cluster names instead.
func sixTestPolis() []Poli {
	return []Poli{
		{ID: "01", Nama: "Klaster 3 Dewasa dan Lansia", Prefix: "A"},
		{ID: "02", Nama: "Lintas Klaster Gigi", Prefix: "B"},
		{ID: "05", Nama: "Klaster 2 Ibu", Prefix: "C"},
		{ID: "20", Nama: "klaster 2 Anak", Prefix: "D"},
		{ID: "70", Nama: "PKG ULTAH", Prefix: "E"},
		{ID: "90", Nama: "Klaster 2 Remaja", Prefix: "F"},
	}
}

// layoutFixture fills the state a screen needs, without clicking through the
// flow: on the smallest windows content sits in the scroll safety net, where
// headless clicks cannot reach it.
func layoutFixture(s screen) *app {
	a := testApp()
	a.screen = s
	a.digits = "123456"
	a.polis = sixTestPolis()
	a.poli = &a.polis[0]
	a.doctors = []Doctor{
		{KodeDokter: "00001", NamaDokter: "dr. Contoh Satu", JamPraktek: "08.00–14.00", Kapasitas: 20},
		{KodeDokter: "00002", NamaDokter: "dr. Contoh Dua", JamPraktek: "14.00–20.00", Kapasitas: 12},
	}
	a.doctor = &a.doctors[0]
	a.lookupRes = &LookupResult{
		Mode: "existing_active",
		Patient: &Patient{
			NoRM:         "123456",
			Nama:         "Pasien Contoh",
			Alamat:       "Dusun Contoh",
			Desa:         "Desa Contoh",
			TanggalLahir: "1970-01-01",
			JenisPasien:  "BPJS NON PBI FASKES LUAR",
			IsBPJS:       true,
		},
		BPJS: &BPJSStatus{IsBPJS: true, Terverifikasi: true},
	}
	a.result = &QueueResult{
		Mode:   "registration",
		Poli:   a.polis[0],
		Dokter: a.doctors[0],
		Queue:  Queue{Kode: "A007", MenungguAhead: 3},
	}
	return a
}

type kioskScreenCase struct {
	name     string
	screen   screen
	actions  []string // buttons rendered in the shared bottom action bar
	controls []string // other tappable controls that must fit horizontally
	last     string   // bottom-most content, used to prove it is not covered
}

// layoutTolerance absorbs sub-pixel text measurement (for example 39.9px
// headings measured against a 40px constant) without hiding real overlap.
const layoutTolerance float32 = 0.5

func rectInsideWindow(r ui.Rect, w, h int) bool {
	return r.X >= -layoutTolerance &&
		r.Y >= -layoutTolerance &&
		r.X+r.W <= float32(w)+layoutTolerance &&
		r.Y+r.H <= float32(h)+layoutTolerance
}

func rectInside(r, box ui.Rect) bool {
	return r.X >= box.X-layoutTolerance &&
		r.Y >= box.Y-layoutTolerance &&
		r.X+r.W <= box.X+box.W+layoutTolerance &&
		r.Y+r.H <= box.Y+box.H+layoutTolerance
}

// TestKioskLayoutAtTargetSizes locks the action bar outside the scrolling
// body at every target size. The bar and the Petugas button may never leave
// the window or overlap each other; normal-size screens must fit above the
// bar without scrolling, while the smallest size may use the scroll safety net
// as long as the bottom content can be scrolled into view above the bar.
func TestKioskLayoutAtTargetSizes(t *testing.T) {
	screens := []kioskScreenCase{
		{
			name:     "home",
			screen:   screenHome,
			controls: []string{"Punya Nomor RM / NIK / BPJS", "Pasien Baru"},
			last:     "Pasien Baru",
		},
		{
			name:     "identify",
			screen:   screenIdentify,
			actions:  []string{"Batal", "Cari"},
			controls: []string{"1", "Kosongkan semua", "Hapus satu angka"},
			last:     "Hapus satu angka",
		},
		{
			name:    "confirm",
			screen:  screenConfirm,
			actions: []string{"Batal", "Bukan Saya", "Ya, Ini Saya"},
			last:    "Sesuai data puskesmas.",
		},
		{
			name:     "poli",
			screen:   screenPoli,
			actions:  []string{"Batal", "Kembali"},
			controls: []string{"Poli Klaster 3 Dewasa dan Lansia", "Poli Klaster 2 Remaja"},
			last:     "Poli Klaster 2 Remaja",
		},
		{
			name:     "doctor",
			screen:   screenDoctor,
			actions:  []string{"Batal", "Ganti Poli"},
			controls: []string{"dr. Contoh Satu", "dr. Contoh Dua"},
			last:     "Praktik 14.00–20.00 · sisa kuota 12",
		},
		{
			name:    "summary",
			screen:  screenSummary,
			actions: []string{"Batal", "Kembali", "Ambil Nomor Antrian"},
			last:    "BPJS NON PBI FASKES LUAR",
		},
		{
			name:    "ticket",
			screen:  screenTicket,
			actions: []string{"Selesai"},
			last:    "Menunggu di depan: 3 orang",
		},
	}

	for _, sz := range targetScreenSizes {
		s := sz
		t.Run(s.name, func(t *testing.T) {
			barTops := map[string]float32{}
			footerTops := map[string]float32{}

			for _, sc := range screens {
				// Capture loop values for the subtest closure.
				t.Run(sc.name, func(t *testing.T) {
					a := layoutFixture(sc.screen)
					tt := ui.NewTester(a.view, s.w, s.h)
					tt.Frame()

					scroll, ok := tt.AccessByRole(ui.RoleScroll, "")
					if !ok {
						t.Fatal("no scroll viewport in the frame")
					}
					scrollRect := scroll.Bounds
					scrollBottom := scrollRect.Y + scrollRect.H

					type namedRect struct {
						name string
						r    ui.Rect
					}
					var boxes []namedRect

					// Action-bar buttons and the staff button must stay inside
					// the window, keep their 72px touch height, and never
					// overlap each other.
					for _, name := range sc.actions {
						info, ok := tt.Access(name)
						if !ok {
							t.Fatalf("action button %q is missing", name)
						}
						r := info.Bounds
						if !rectInsideWindow(r, s.w, s.h) {
							t.Errorf("action button %q leaves the %dx%d window: %+v", name, s.w, s.h, r)
						}
						if r.H < navButtonHeight-layoutTolerance {
							t.Errorf("action button %q is %.1fpx high, want at least %.0fpx: %+v",
								name, r.H, navButtonHeight, r)
						}
						if r.W <= 0 || r.H <= 0 {
							t.Errorf("action button %q has no visible area: %+v", name, r)
						}
						boxes = append(boxes, namedRect{name, r})
					}

					petugasInfo, ok := tt.Access("Petugas")
					if !ok {
						t.Fatal("Petugas button is missing")
					}
					petugas := petugasInfo.Bounds
					if !rectInsideWindow(petugas, s.w, s.h) {
						t.Errorf("Petugas leaves the %dx%d window: %+v", s.w, s.h, petugas)
					}
					boxes = append(boxes, namedRect{"Petugas", petugas})
					footerTops[sc.name] = petugas.Y

					// Other controls may sit inside the scroll on the smallest
					// window, but they must never run off the sides.
					for _, name := range sc.controls {
						info, ok := tt.Access(name)
						if !ok {
							t.Fatalf("control %q is missing", name)
						}
						r := info.Bounds
						if r.X < -layoutTolerance || r.X+r.W > float32(s.w)+layoutTolerance {
							t.Errorf("control %q leaves the %dx%d window horizontally: %+v",
								name, s.w, s.h, r)
						}
						if sc.screen == screenHome {
							// The landing screen has no scroll need: both
							// choice buttons must also be fully visible and
							// non-overlapping.
							if !rectInsideWindow(r, s.w, s.h) {
								t.Errorf("home button %q leaves the %dx%d window: %+v",
									name, s.w, s.h, r)
							}
							boxes = append(boxes, namedRect{name, r})
						}
					}

					for i := 0; i < len(boxes); i++ {
						for j := i + 1; j < len(boxes); j++ {
							if overlap(boxes[i].r, boxes[j].r) {
								t.Errorf("%q %+v overlaps %q %+v at %dx%d",
									boxes[i].name, boxes[i].r, boxes[j].name, boxes[j].r, s.w, s.h)
							}
						}
					}

					// The scroll viewport ends above the action bar (or the
					// footer when the screen has no action bar), so the bar
					// cannot cover content; the footer sits below the bar.
					barTop, barBottom := float32(0), float32(0)
					if len(sc.actions) > 0 {
						barTop = boxes[0].r.Y
						barBottom = boxes[0].r.Y + boxes[0].r.H
						for _, b := range boxes[1:len(sc.actions)] {
							if abs(b.r.Y-barTop) > layoutTolerance {
								t.Errorf("action buttons are not on one row: %.1f vs %.1f",
									b.r.Y, barTop)
							}
							if b.r.Y+b.r.H > barBottom {
								barBottom = b.r.Y + b.r.H
							}
						}
						barTops[sc.name] = barTop
						if scrollBottom > barTop+layoutTolerance {
							t.Errorf("action bar top %.1f covers the scroll viewport ending at %.1f",
								barTop, scrollBottom)
						}
						if barBottom > petugas.Y+layoutTolerance {
							t.Errorf("action bar bottom %.1f overlaps the footer at %.1f",
								barBottom, petugas.Y)
						}
					} else if scrollBottom > petugas.Y+layoutTolerance {
						t.Errorf("footer top %.1f covers the scroll viewport ending at %.1f",
							petugas.Y, scrollBottom)
					}

					// At 1280x1024, 1024x768 and the 125% size every screen
					// must fit without scrolling. At 150% the content may sit
					// in the safety net but must scroll fully into view.
					lastInfo, ok := tt.Access(sc.last)
					if !ok {
						t.Fatalf("content %q is missing", sc.last)
					}
					last := lastInfo.Bounds
					if last.X < -layoutTolerance || last.X+last.W > float32(s.w)+layoutTolerance {
						t.Errorf("content %q leaves the window horizontally: %+v", sc.last, last)
					}
					fits := last.Y >= scrollRect.Y-layoutTolerance &&
						last.Y+last.H <= scrollBottom+layoutTolerance
					if s.w >= 819 && !fits {
						t.Errorf("%s does not fit above the action bar at %dx%d: content %+v, viewport %+v",
							sc.name, s.w, s.h, last, scrollRect)
					}

					// Scroll all the way down: the last content must become
					// fully visible inside the viewport, never behind the bar.
					tt.Scroll(
						scrollRect.X+scrollRect.W/2,
						scrollRect.Y+scrollRect.H/2,
						0, 4000,
					)
					lastInfo, _ = tt.Access(sc.last)
					last = lastInfo.Bounds
					if !rectInside(last, scrollRect) {
						t.Errorf("%s: content %q is not reachable inside the scroll viewport at %dx%d: content %+v, viewport %+v",
							sc.name, sc.last, s.w, s.h, last, scrollRect)
					}
					if last.Y+last.H > scrollBottom+layoutTolerance {
						t.Errorf("%s: scrolled content %q overlaps the action bar at %dx%d: %+v",
							sc.name, sc.last, s.w, s.h, last)
					}

					// The bar must also work under the pointer after the
					// scroll: Batal is on every in-flow screen.
					if containsString(sc.actions, "Batal") {
						if err := tt.Click("Batal"); err != nil {
							t.Errorf("Batal is not tappable at %dx%d on %s: %v", s.w, s.h, sc.name, err)
						} else if a.screen != screenHome {
							t.Errorf("Batal did not return to home at %dx%d on %s (screen %d)",
								s.w, s.h, sc.name, a.screen)
						}
					}
					if sc.screen == screenHome {
						if err := tt.Click("Petugas"); err != nil {
							t.Errorf("Petugas is not tappable at %dx%d: %v", s.w, s.h, err)
						} else if !a.staffOpen {
							t.Errorf("Petugas did not open the staff dialog at %dx%d", s.w, s.h)
						}
					}
					if containsString(sc.actions, "Selesai") {
						if err := tt.Click("Selesai"); err != nil {
							t.Errorf("Selesai is not tappable at %dx%d: %v", s.w, s.h, err)
						} else if a.screen != screenHome {
							t.Errorf("Selesai did not return to home at %dx%d (screen %d)",
								s.w, s.h, a.screen)
						}
					}
				})
			}

			// The action bar and footer stay on the same row on every screen
			// at a given window size.
			for name, y := range barTops {
				for other, oy := range barTops {
					if abs(y-oy) > layoutTolerance {
						t.Errorf("action bar moved between %s (y=%.1f) and %s (y=%.1f) at %dx%d",
							name, y, other, oy, s.w, s.h)
					}
				}
			}
			for name, y := range footerTops {
				for other, oy := range footerTops {
					if abs(y-oy) > layoutTolerance {
						t.Errorf("Petugas moved between %s (y=%.1f) and %s (y=%.1f) at %dx%d",
							name, y, other, oy, s.w, s.h)
					}
				}
			}
		})
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// TestSixPolisFitReport records which sizes show all six poli cards without
// scrolling. Six cards fit at 1280x1024, 1024x768 and 819x614 (125%); at
// 683x512 (150%) the grid clamps at 120px per card and needs the scroll safety
// net, so the smallest target size that fits is reported.
func TestSixPolisFitReport(t *testing.T) {
	smallest := ""
	for _, sz := range targetScreenSizes {
		a := layoutFixture(screenPoli)
		tt := ui.NewTester(a.view, sz.w, sz.h)
		tt.Frame()

		scroll, ok := tt.AccessByRole(ui.RoleScroll, "")
		if !ok {
			t.Fatalf("%s: no scroll viewport in the frame", sz.name)
		}
		lastInfo, ok := tt.Access("Poli Klaster 2 Remaja")
		if !ok {
			t.Fatalf("%s: last poli card is missing", sz.name)
		}

		sr, last := scroll.Bounds, lastInfo.Bounds
		fits := last.Y >= sr.Y-layoutTolerance &&
			last.Y+last.H <= sr.Y+sr.H+layoutTolerance
		t.Logf("%s: 6 poli muat tanpa scroll=%v (kartu terakhir y=%.1f..%.1f, viewport y=%.1f..%.1f)",
			sz.name, fits, last.Y, last.Y+last.H, sr.Y, sr.Y+sr.H)
		if sz.w >= 819 && !fits {
			t.Errorf("%s: 6 poli cards must fit without scrolling", sz.name)
		}
		if fits {
			smallest = sz.name
		}
	}
	if smallest == "" {
		t.Fatal("no target size shows all six poli cards")
	}
	t.Logf("ukuran terkecil di antara target yang memuat 6 poli tanpa scroll: %s", smallest)
}

// overlap reports whether two boxes intersect.
func overlap(a, b ui.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}
