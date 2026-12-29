package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func readLogDir(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out.Write(data)
	}
	return out.String()
}

// Selesai sits centered in the ticket body, below the information block,
// instead of in the bottom-right action bar.
func TestTicketSelesaiPlacement(t *testing.T) {
	cases := []struct {
		name string
		w, h int
	}{
		{"1920x1080", 1920, 1080},
		{"1280x1024", 1280, 1024},
		{"1024x768", 1024, 768},
		{"819x614-125pct", 819, 614},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := layoutFixture(screenTicket)
			tt := ui.NewTester(a.view, c.w, c.h)
			tt.Frame()

			if !a.actions().empty() {
				t.Errorf("ticket action bar is not empty: %+v", a.actions())
			}
			doneInfo, ok := tt.Access("Selesai (10)")
			if !ok {
				t.Fatalf("Selesai (10) is missing, texts: %q", tt.Texts())
			}
			done := doneInfo.Bounds
			if abs(done.W-360) > 1 {
				t.Errorf("Selesai width %.1f, want 360", done.W)
			}
			if abs(done.H-72) > layoutTolerance {
				t.Errorf("Selesai height %.1f, want 72", done.H)
			}
			if center := done.X + done.W/2; abs(center-float32(c.w)/2) > 2 {
				t.Errorf("Selesai center x=%.1f, want centered at %.1f", center, float32(c.w)/2)
			}

			lastInfo, ok := tt.Access("Menunggu di depan: 3 orang")
			if !ok {
				t.Fatal("last ticket info line is missing")
			}
			gap := done.Y - (lastInfo.Bounds.Y + lastInfo.Bounds.H)
			if gap < 0 || gap > 32 {
				t.Errorf("Selesai is %.1fpx below the info block, want it directly below", gap)
			}

			scroll, ok := tt.AccessByRole(ui.RoleScroll, "")
			if !ok {
				t.Fatal("scroll viewport is missing")
			}
			if done.Y+done.H > scroll.Bounds.Y+scroll.Bounds.H+layoutTolerance {
				t.Errorf("Selesai %+v is below the scroll viewport %+v", done, scroll.Bounds)
			}
			petugasInfo, ok := tt.Access("Petugas")
			if !ok {
				t.Fatal("Petugas button is missing")
			}
			if overlap(done, petugasInfo.Bounds) {
				t.Errorf("Selesai %+v overlaps Petugas %+v", done, petugasInfo.Bounds)
			}
		})
	}
}

// A ticket screen without a queue result keeps its old empty/busy behavior:
// Kembali in the action bar, no Selesai button and no ticket countdown.
func TestTicketEmptyOrBusyHasNoCountdown(t *testing.T) {
	a := testApp()
	a.screen = screenTicket
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()

	if !tt.HasText("Nomor antrian tidak tersedia.") {
		t.Fatalf("empty ticket message is missing, texts: %q", tt.Texts())
	}
	if tt.HasText("Selesai") {
		t.Errorf("Selesai must not show without a queue number, texts: %q", tt.Texts())
	}
	if a.ticketCounting {
		t.Error("ticket countdown started without a queue number")
	}
	if a.actions().empty() {
		t.Fatal("empty ticket should keep Kembali in the action bar")
	}
	if _, ok := tt.Access("Kembali"); !ok {
		t.Errorf("Kembali is missing from the empty ticket screen, texts: %q", tt.Texts())
	}

	tt.Advance(10 * time.Second)
	if a.screen != screenTicket {
		t.Fatalf("empty ticket reset after 10s, want it to wait for the idle timer")
	}
	tt.Advance(111 * time.Second)
	if a.screen != screenHome {
		t.Errorf("screen %d after 121 idle seconds, want home", a.screen)
	}
}

// The button label counts down once per second from the configured duration
// and the screen returns to start on its own at zero.
func TestTicketCountdownLabelAndReset(t *testing.T) {
	a := layoutFixture(screenTicket)
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()

	if !tt.HasText("Selesai (10)") {
		t.Fatalf("initial ticket label is missing, texts: %q", tt.Texts())
	}
	for left := 9; left >= 1; left-- {
		tt.Advance(time.Second)
		label := fmt.Sprintf("Selesai (%d)", left)
		if a.screen != screenTicket {
			t.Fatalf("left=%d: screen %d, want ticket", left, a.screen)
		}
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("left=%d: label %q is missing, texts: %q", left, label, tt.Texts())
		}
	}
	tt.Advance(time.Second)
	if a.screen != screenHome {
		t.Fatalf("screen %d after 10 seconds, want home", a.screen)
	}
	if a.result != nil {
		t.Error("ticket result was not cleared on automatic reset")
	}
	if a.ticketCounting || !a.ticketLastTick.IsZero() {
		t.Errorf("countdown state not cleared: counting=%t last=%v", a.ticketCounting, a.ticketLastTick)
	}
	if tt.HasText("Selesai") {
		t.Errorf("Selesai is still shown after reset, texts: %q", tt.Texts())
	}
}

// A screen touch must not postpone the automatic reset.
func TestTicketTouchDoesNotExtendCountdown(t *testing.T) {
	a := layoutFixture(screenTicket)
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()

	tt.Advance(3 * time.Second)
	if _, ok := tt.Find("Selesai (7)"); !ok {
		t.Fatalf("want Selesai (7) after 3s, texts: %q", tt.Texts())
	}
	a.touch()
	tt.Frame()
	if _, ok := tt.Find("Selesai (7)"); !ok {
		t.Fatalf("touch changed the countdown, texts: %q", tt.Texts())
	}
	tt.Advance(7 * time.Second)
	if a.screen != screenHome {
		t.Fatalf("screen %d after 10s, want home: touch extended the countdown", a.screen)
	}
}

// The staff dialog pauses the countdown and closing it resumes from the same
// remaining time.
func TestTicketCountdownPausesInStaffDialog(t *testing.T) {
	a := layoutFixture(screenTicket)
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()

	tt.Advance(3 * time.Second)
	if _, ok := tt.Find("Selesai (7)"); !ok {
		t.Fatalf("want Selesai (7) after 3s, texts: %q", tt.Texts())
	}
	if err := tt.Click("Petugas"); err != nil {
		t.Fatalf("open staff dialog: %v", err)
	}
	if !a.staffOpen {
		t.Fatal("staff dialog did not open")
	}
	tt.Advance(30 * time.Second)
	if a.screen != screenTicket {
		t.Fatalf("screen %d while staff dialog open, want ticket", a.screen)
	}
	if err := tt.Click("Batal"); err != nil {
		t.Fatalf("close staff dialog: %v", err)
	}
	if a.staffOpen {
		t.Fatal("staff dialog did not close")
	}
	if _, ok := tt.Find("Selesai (7)"); !ok {
		t.Fatalf("countdown changed while paused, want Selesai (7), texts: %q", tt.Texts())
	}
	tt.Advance(6 * time.Second)
	if a.screen != screenTicket {
		t.Fatalf("screen %d after resuming 6s, want ticket", a.screen)
	}
	if _, ok := tt.Find("Selesai (1)"); !ok {
		t.Fatalf("want Selesai (1) after resuming 6s, texts: %q", tt.Texts())
	}
	tt.Advance(time.Second)
	if a.screen != screenHome {
		t.Fatalf("screen %d after resuming 7s, want home", a.screen)
	}
}

// On the ticket screen the 20-second idle warning is hidden and the 120-second
// idle reset never cuts a configured countdown short.
func TestTicketHeaderAndIdleDoNotOverrideCountdown(t *testing.T) {
	a := layoutFixture(screenTicket)
	a.cfg.TicketResetSeconds = 200
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()

	tt.Advance(101 * time.Second)
	if tt.HasText("Layar kembali ke awal") {
		t.Errorf("idle warning appeared on the ticket screen, texts: %q", tt.Texts())
	}
	if a.screen != screenTicket {
		t.Fatalf("screen %d at 101s, want ticket", a.screen)
	}
	tt.Advance(20 * time.Second)
	if a.screen != screenTicket {
		t.Fatalf("screen %d at 121s, want ticket: idle reset must not override the countdown", a.screen)
	}
	tt.Advance(79 * time.Second)
	if a.screen != screenHome {
		t.Fatalf("screen %d at 200s, want home", a.screen)
	}
}

// The configured duration applies when the number appears.
func TestTicketCountdownUsesConfiguredDuration(t *testing.T) {
	cfg := &Config{Mock: true, PoscheckID: "01", TicketResetSeconds: 5}
	a := newApp(cfg, nil, newMockAPI())
	a.screen = screenTicket
	a.result = ticketResult()
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()
	if !tt.HasText("Selesai (5)") {
		t.Fatalf("want Selesai (5), texts: %q", tt.Texts())
	}
	tt.Advance(4 * time.Second)
	if _, ok := tt.Find("Selesai (1)"); !ok {
		t.Fatalf("want Selesai (1) after 4s, texts: %q", tt.Texts())
	}
	tt.Advance(time.Second)
	if a.screen != screenHome {
		t.Fatalf("screen %d after 5s, want home", a.screen)
	}
}

// The automatic reset writes the agreed log line.
func TestTicketAutoResetLogs(t *testing.T) {
	dir := t.TempDir()
	a := layoutFixture(screenTicket)
	a.log = NewLogger(dir)
	defer a.log.Close()
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()

	tt.Advance(10 * time.Second)
	if a.screen != screenHome {
		t.Fatalf("screen %d after 10s, want home", a.screen)
	}
	logs := readLogDir(t, dir)
	if !strings.Contains(logs, "tiket: reset otomatis") {
		t.Errorf("log does not contain %q:\n%s", "tiket: reset otomatis", logs)
	}
}

// The countdown starts as soon as a number appears from the real flow.
func TestTicketCountdownStartsWithNumber(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)
	clickAll(t, tt, "Pasien Baru", "Poli Gigi", "Ambil Nomor Antrian")

	if a.screen != screenTicket {
		t.Fatalf("screen %d, want ticket", a.screen)
	}
	if _, ok := tt.Find("Selesai (10)"); !ok {
		t.Fatalf("countdown did not start with the number, texts: %q", tt.Texts())
	}
	tt.Advance(time.Second)
	if _, ok := tt.Find("Selesai (9)"); !ok {
		t.Fatalf("countdown did not tick, texts: %q", tt.Texts())
	}
}

// ticket_reset_seconds defaults to 10, clamps values below 5 to 5, and a
// malformed value never stops config.json from loading.
func TestTicketResetSecondsConfig(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		{"absent", `{"mock":true}`, 10},
		{"zero", `{"mock":true,"ticket_reset_seconds":0}`, 10},
		{"negative", `{"mock":true,"ticket_reset_seconds":-5}`, 10},
		{"string", `{"mock":true,"ticket_reset_seconds":"abc"}`, 10},
		{"bool", `{"mock":true,"ticket_reset_seconds":true}`, 10},
		{"fraction", `{"mock":true,"ticket_reset_seconds":7.5}`, 10},
		{"null", `{"mock":true,"ticket_reset_seconds":null}`, 10},
		{"below_min", `{"mock":true,"ticket_reset_seconds":3}`, 5},
		{"minimum", `{"mock":true,"ticket_reset_seconds":5}`, 5},
		{"custom", `{"mock":true,"ticket_reset_seconds":15}`, 15},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(c.body), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("CONFIG_FILE", path)
			cfg, _, err := LoadConfig()
			if err != nil {
				t.Fatalf("config with %s ticket_reset_seconds must load: %v", c.name, err)
			}
			if got := int(cfg.TicketResetSeconds); got != c.want {
				t.Errorf("TicketResetSeconds=%d, want %d", got, c.want)
			}
			if got := cfg.ticketResetSeconds(); got != c.want {
				t.Errorf("ticketResetSeconds()=%d, want %d", got, c.want)
			}
			if !cfg.Mock {
				t.Error("the rest of config.json was lost")
			}
		})
	}
}
