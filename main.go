package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// idleTimeout per the PRD: the screen returns to start after 120 seconds
	// without touch, with a warning starting at second 100.
	idleTimeout = 120 * time.Second
	idleWarn    = idleTimeout - 20*time.Second

	requestTimeout = 20 * time.Second

	// maxBPJSInactiveAttempts is the total number of registration attempts
	// for an existing patient whose BPJS keeps coming back inactive. After
	// the first two, the next press takes a blank/number-only queue instead
	// of asking the server to register the inactive card again.
	maxBPJSInactiveAttempts = 3
)

type screen int

const (
	screenHome screen = iota
	screenIdentify
	screenConfirm
	screenPoli
	screenDoctor
	screenSummary
	screenTicket
)

// apiClient is the part of the server used by the kiosk. Separated from
// *Client so screen flows can be tested with a mock and no network.
type apiClient interface {
	Lookup(ctx context.Context, identType, value string, pcare bool) (*LookupResult, error)
	Poli(ctx context.Context) ([]Poli, error)
	Doctors(ctx context.Context, poliID string) (*DoctorList, error)
	Queue(ctx context.Context, body QueueBody) (*QueueResult, error)
}

// app is the kiosk state. Every field is touched from the UI thread; network
// call results come in via Window.Update.
type app struct {
	cfg   *Config
	log   *Logger
	api   apiClient
	theme *ui.Theme
	// update writes state from another goroutine onto the UI thread. Nil in
	// tests, where work runs inline so frame order is deterministic.
	update func(func())

	screen screen
	// digits is the identity box content as-is. The type is not stored:
	// the digit count decides, via ParseIdentifier.
	digits string
	// blank is chosen for a new patient: queue mode `blank`, no identity.
	blank bool

	lookupRes *LookupResult
	polis     []Poli
	poli      *Poli
	doctors   []Doctor
	doctor    *Doctor
	result    *QueueResult

	// bpjsInactiveAttempts counts consecutive BPJS_INACTIVE answers at the
	// final queue step. After two, the next press falls back to a blank queue
	// so the patient still gets a number.
	bpjsInactiveAttempts int
	// fallbackActive switches the current session to a blank/new queue after
	// repeated BPJS_INACTIVE answers. The saved patient keeps the paper
	// useful even though the queue itself carries no identity.
	fallbackActive  bool
	fallbackPatient *Patient
	fallbackBPJS    *BPJSStatus

	busy   bool
	errMsg string

	// gen rises on every reset, so late server answers (after the patient
	// left) are discarded.
	gen int

	touchedAt time.Time
	// now is the time of the last frame. Stored so the remaining time on
	// screen uses the same clock as the timer, including under test.
	now time.Time

	// ticketLeft is the remaining time before the ticket screen resets
	// itself. ticketLastTick is the last frame time counted into it and is
	// zero while the staff dialog pauses the countdown.
	ticketLeft     time.Duration
	ticketCounting bool
	ticketLastTick time.Time

	// staffOpen shows the staff dialog. While open, the idle timer stops
	// so staff are not thrown back to the start screen while working.
	staffOpen bool
	// fullscreen is the current display mode: true means the kiosk covers
	// the screen. Staff can turn it off from the Petugas dialog, for example to
	// open another app without killing the kiosk. Not saved to
	// config.json: kiosk mode must be the starting state every time the app
	// runs.
	fullscreen bool
	// setFullscreen applies the display mode to the MyGo window. Filled in by
	// main() with the real window; nil in tests, where nothing can be moved.
	setFullscreen func(bool)
	// prn prints the queue card after a number is issued. Nil when printing is
	// off, in tests, or when no printer was configured. Printing is best
	// effort, so a nil printer is a no-op rather than an error.
	prn printer
	// printNote is the last printer test result. Printing is silent and never
	// blocks the kiosk, so this is the only place staff can find out that a
	// printer is unplugged or out of paper.
	printNote string
	// quit closes the app. Filled in by main() with the MyGo Window/App; nil
	// in tests, where closing the app means nothing.
	quit func()
}

func newApp(cfg *Config, lg *Logger, api apiClient) *app {
	// windowed: true means the window is already normal; do not show a mode
	// switch button that changes nothing.
	return &app{cfg: cfg, log: lg, api: api, theme: themeFor(cfg.Theme), fullscreen: !cfg.Windowed}
}

// testPrint sends a sample card. The result is shown in the dialog and
// logged, never as a modal: staff testing a printer should not have to dismiss
// anything to get back to the queue.
func (a *app) testPrint() {
	job := encodeCardJob(sampleCard(a.cfg, a.now), a.renderOptions(), a.cfg.cardJobOptions())
	a.printNote = "Mengirim ke " + a.prn.String() + "..."
	a.async(func() func() {
		err := a.prn.Print(job, 1)
		return func() {
			if err != nil {
				a.printNote = "Gagal: " + err.Error()
				a.log.Error("tes cetak gagal: %v", err)
				return
			}
			a.printNote = "Terkirim ke " + a.prn.String()
			a.log.Event("tes cetak terkirim ke %s", a.prn)
		}
	})
}

// ticketResetDuration is the configured wait before the ticket screen resets.
func (a *app) ticketResetDuration() time.Duration {
	return time.Duration(a.cfg.ticketResetSeconds()) * time.Second
}

// ticketNextTick is the delay to the next visible second change: the label
// uses ceil(remaining), so the next tick is when it drops by one.
func ticketNextTick(left time.Duration) time.Duration {
	secs := int((left + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	d := left - time.Duration(secs-1)*time.Second
	if d <= 0 {
		return time.Second
	}
	return d
}

// ticketResetLabel is the Selesai button label with the remaining seconds.
func (a *app) ticketResetLabel() string {
	left := a.ticketLeft
	if !a.ticketCounting {
		left = a.ticketResetDuration()
	}
	secs := int((left + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	return fmt.Sprintf("Selesai (%d)", secs)
}

// tick maintains the 120-second idle timer and the ticket countdown. Every
// frame still far from the limit requests one more frame, so both run while
// the patient is idle.
func (a *app) tick(c *ui.Context) {
	now := c.Now()
	a.now = now
	if a.touchedAt.IsZero() {
		a.touchedAt = now
	}

	// The ticket countdown starts when the number appears and ignores touches.
	// While the staff dialog is open it pauses: the elapsed time is counted up
	// to the frame that opened the dialog, then the clock is frozen until the
	// dialog closes.
	if a.screen == screenTicket && a.result != nil {
		if a.staffOpen {
			if !a.ticketLastTick.IsZero() {
				if elapsed := now.Sub(a.ticketLastTick); elapsed > 0 {
					a.ticketLeft -= elapsed
				}
				a.ticketLastTick = time.Time{}
			}
			a.touchedAt = now
			return
		}
		if !a.ticketCounting {
			a.ticketCounting = true
			a.ticketLeft = a.ticketResetDuration()
		}
		if a.ticketLastTick.IsZero() {
			a.ticketLastTick = now
		} else {
			if elapsed := now.Sub(a.ticketLastTick); elapsed > 0 {
				a.ticketLeft -= elapsed
			}
			a.ticketLastTick = now
		}
		if a.ticketLeft <= 0 {
			a.log.Event("tiket: reset otomatis")
			a.reset()
			a.touchedAt = now
			return
		}
		c.After(ticketNextTick(a.ticketLeft))
		return
	}

	// While the staff menu is open, the screen must not reset itself: staff
	// are working, it is not a patient who left.
	if a.staffOpen {
		a.touchedAt = now
		return
	}
	if now.Sub(a.touchedAt) >= idleTimeout {
		if a.screen != screenHome {
			a.log.Event("reset otomatis setelah %s diam di layar %d", idleTimeout, a.screen)
			a.reset()
		}
		a.touchedAt = now
		return
	}
	if a.screen != screenHome {
		c.After(time.Second)
	}
}

// touch records the last touch. The time comes from the frame being built,
// not time.Now(), so it matches the timer clock above.
func (a *app) touch() { a.touchedAt = a.now }

func (a *app) reset() {
	a.gen++
	a.screen = screenHome
	a.digits = ""
	a.blank = false
	a.lookupRes = nil
	a.polis = nil
	a.poli = nil
	a.doctors = nil
	a.doctor = nil
	a.result = nil
	a.busy = false
	a.errMsg = ""
	a.clearBPJSFallback()
	a.ticketLeft = 0
	a.ticketCounting = false
	a.ticketLastTick = time.Time{}
}

// clearBPJSFallback drops the retry/fallback state. It runs whenever the
// identity changes or the session ends; going back one screen keeps it, so
// the third attempt still takes a blank number.
func (a *app) clearBPJSFallback() {
	a.bpjsInactiveAttempts = 0
	a.fallbackActive = false
	a.fallbackPatient = nil
	a.fallbackBPJS = nil
}

// cancel is the one-tap way back to the start screen. It is deliberately
// separate from goBack: going back keeps the session, cancel throws it away.
func (a *app) cancel() {
	a.touch()
	a.log.Event("batal ditekan di layar %d", a.screen)
	a.reset()
}

// goBack moves one screen back without clearing the digits. A list screen
// that is still loading bumps gen, so a late answer cannot move the patient
// to a screen they already left.
func (a *app) goBack() {
	a.touch()
	a.errMsg = ""
	switch a.screen {
	case screenConfirm:
		a.lookupRes = nil
		a.clearBPJSFallback()
		a.screen = screenIdentify
	case screenPoli:
		a.gen++
		a.busy = false
		if a.blank || a.lookupRes == nil {
			a.reset()
			return
		}
		a.screen = screenConfirm
	case screenDoctor:
		a.gen++
		a.busy = false
		a.doctor = nil
		a.screen = screenPoli
	case screenSummary:
		if len(a.doctors) > 1 {
			a.screen = screenDoctor
		} else {
			a.screen = screenPoli
		}
	default:
		a.reset()
	}
}

// async runs work in a goroutine then applies the result on the UI thread.
// Without a window (tests) work runs inline, so clicks and state changes stay
// in the order the test reads them.
func (a *app) async(work func() func()) {
	if a.update == nil {
		if done := work(); done != nil {
			done()
		}
		return
	}
	go func() {
		done := work()
		if done == nil {
			return
		}
		a.update(done)
	}()
}

// wait delays a retry. In tests there is no sleeping: time is advanced
// through the tester, not by holding a goroutine.
func (a *app) wait(d time.Duration) {
	if a.update == nil {
		return
	}
	time.Sleep(d)
}

func (a *app) fail(what string, err error) {
	a.busy = false
	a.errMsg = errorText(err)
	a.log.Error("%s: %v", what, err)
}

// --- screen actions -------------------------------------------------------

func (a *app) startIdentify() {
	a.screen = screenIdentify
	a.digits = ""
	a.blank = false
	a.errMsg = ""
	a.clearBPJSFallback()
}

// startBlank is for patients with no record in SIMPUS yet. The server only
// issues a number (mode=blank); registration still happens at the counter.
func (a *app) startBlank() {
	a.blank = true
	a.lookupRes = nil
	a.poli = nil
	a.doctor = nil
	a.errMsg = ""
	a.clearBPJSFallback()
	a.screen = screenPoli
	a.loadPolis()
}

func (a *app) search() {
	// The identity type and the digits sent are read in one place, from the
	// box content as-is. The Cari button is already dead if the digits are
	// invalid; the guard also keeps a second Enter or tap from starting a
	// second lookup while the first one is still running.
	if a.busy {
		return
	}
	parsed := ParseIdentifier(a.digits)
	if !parsed.OK() {
		return
	}
	identType, value := parsed.Kind, parsed.Value
	a.busy, a.errMsg = true, ""
	// A new search is a new attempt sequence: the retry/fallback state from
	// the previous identity must not follow this patient.
	a.clearBPJSFallback()

	gen := a.gen

	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		res, err := a.api.Lookup(ctx, identType, value, false)
		return func() {
			if a.gen != gen {
				return
			}
			a.busy = false
			if err != nil {
				a.fail("lookup", err)
				return
			}
			a.lookupRes = res
			a.log.Event("lookup jenis=%s mode=%s", identType, res.Mode)
			a.screen = screenConfirm
		}
	})
}

func (a *app) loadPolis() {
	a.busy, a.errMsg = true, ""
	gen := a.gen

	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		list, err := a.api.Poli(ctx)
		return func() {
			if a.gen != gen {
				return
			}
			a.busy = false
			if err != nil {
				a.fail("daftar poli", err)
				return
			}
			a.polis = list
		}
	})
}

func (a *app) choosePoli(p Poli) {
	poli := p
	a.poli = &poli
	a.doctor = nil
	a.errMsg = ""
	a.screen = screenDoctor
	a.loadDoctors(p.ID)
}

func (a *app) loadDoctors(poliID string) {
	a.busy = true
	gen := a.gen

	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		list, err := a.api.Doctors(ctx, poliID)
		return func() {
			if a.gen != gen {
				return
			}
			a.busy = false
			if err != nil {
				a.fail("daftar dokter", err)
				return
			}
			a.doctors = list.Dokter
			// One doctor: nothing to choose.
			if list.Otomatis && list.Dipilih != nil {
				a.doctor = list.Dipilih
				a.screen = screenSummary
			}
		}
	})
}

func (a *app) queueBody() QueueBody {
	// Mode is decided in one place via ModeForLookup, then the body follows
	// the server rules: blank mode rejects identity and petugas_id
	// (400 INVALID_INPUT). A BPJS fallback deliberately takes the blank path
	// with the same poli/doctor/poscheck.
	mode := "blank"
	if !a.fallbackActive && !a.blank && a.lookupRes != nil {
		mode = ModeForLookup(a.lookupRes)
	}
	return a.queueBodyForMode(mode)
}

func (a *app) queueBodyForMode(mode string) QueueBody {
	body := QueueBody{
		PoliID:     a.poli.ID,
		KodeDokter: a.doctor.KodeDokter,
		PoscheckID: a.cfg.PoscheckID,
		DryRun:     a.cfg.DryRun,
		Mode:       mode,
	}
	if mode != "registration" {
		return body
	}

	body.PetugasID = a.cfg.PetugasID
	// pcare=true so "Nama Faskes" is filled in SIMPUS.
	body.PCare = true
	// The identity type is read from the digit count, same as during lookup.
	parsed := ParseIdentifier(a.digits)
	switch parsed.Kind {
	case kindRM:
		body.NoRM = parsed.Value
	case kindNIK:
		body.NIK = parsed.Value
	case kindBPJS:
		body.NoBPJS = parsed.Value
	}
	return body
}

// startBPJSFallback saves the patient from the last lookup and switches the
// queue body to blank. This is used only after repeated BPJS_INACTIVE answers,
// so the patient still gets a number; the saved identity is printed on paper.
func (a *app) startBPJSFallback() {
	if a.fallbackActive || a.blank || a.lookupRes == nil || a.lookupRes.Patient == nil {
		return
	}
	p := *a.lookupRes.Patient
	// The server has just verified that this patient's BPJS is not active.
	// Mark the saved copy so the printed guarantee carries (NONAKTIF), even
	// when SIMPUS has no explicit patient type.
	p.IsBPJS = true
	a.fallbackPatient = &p

	inactive := false
	b := &BPJSStatus{IsBPJS: true, Terverifikasi: true, Aktif: &inactive}
	if a.lookupRes.BPJS != nil {
		copy := *a.lookupRes.BPJS
		b = &copy
		b.IsBPJS = true
		b.Terverifikasi = true
		b.Aktif = &inactive
	}
	a.fallbackBPJS = b
	a.fallbackActive = true
}

// applyBPJSFallback adds the saved patient and the non-active marker to the
// blank queue result. The ticket screen keeps using the blank result; only the
// printed card and the local result carry the identity.
func (a *app) applyBPJSFallback(res *QueueResult) *QueueResult {
	if res == nil || !a.fallbackActive || a.fallbackPatient == nil {
		return res
	}
	res.Patient = a.fallbackPatient
	res.BPJS = a.fallbackBPJS
	res.FallbackNonAktif = true
	return res
}

// showTicket is the single place a successful queue lands on screen. Both the
// normal path and ALREADY_REGISTERED come through here, so the card is
// printed exactly once per number.
func (a *app) showTicket(res *QueueResult) {
	a.result = res
	a.screen = screenTicket
	a.ticketCounting = res != nil
	a.ticketLastTick = time.Time{}
	if a.ticketCounting {
		a.ticketLeft = a.ticketResetDuration()
	} else {
		a.ticketLeft = 0
	}
	a.printTicket(res)
}

// printTicket sends the two-sheet card to the printer. Best effort: the number is
// already on screen and in SIMPUS, so a dead printer must not stop the kiosk
// or alarm the patient. Failures are logged for staff and nothing else.
func (a *app) printTicket(res *QueueResult) {
	if a.prn == nil || res == nil {
		return
	}
	card := cardFromQueue(res, a.cfg, a.now)
	job := encodeCardJob(card, a.renderOptions(), a.cfg.cardJobOptions())
	copies := a.cfg.Print.printCopies()

	// Printing runs off the UI thread: a slow or unreachable printer must not
	// freeze the kiosk on the ticket screen.
	a.async(func() func() {
		err := a.prn.Print(job, copies)
		return func() {
			if err != nil {
				a.log.Error("cetak tiket kode=%s gagal: %v", card.Code, err)
				return
			}
			a.log.Event("cetak tiket kode=%s copies=%d varian=%s lebar=%d",
				card.Code, copies, card.Variant, a.cfg.Print.printWidthDots())
		}
	})
}

func (a *app) renderOptions() renderOptions {
	return renderOptions{WidthDots: a.cfg.Print.printWidthDots()}
}

// submit takes a queue number. QUEUE_BUSY is retried at 1s/2s per the
// contract; other errors are shown immediately.
func (a *app) submit() {
	// The first two BPJS_INACTIVE answers stay on the summary with the
	// existing error, so the patient can retry or cancel. The next press
	// takes a blank/new number instead of asking the server to register the
	// inactive card again; the paper keeps the saved identity.
	if !a.fallbackActive && a.bpjsInactiveAttempts >= maxBPJSInactiveAttempts-1 {
		a.startBPJSFallback()
	}
	body := a.queueBody()
	a.busy, a.errMsg = true, ""
	gen := a.gen

	a.async(func() func() {
		var (
			res *QueueResult
			err error
		)
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				a.wait(time.Duration(1<<uint(attempt-1)) * time.Second)
			}
			ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
			res, err = a.api.Queue(ctx, body)
			cancel()
			if err == nil || !IsRetryable(err) {
				break
			}
		}
		return func() {
			if a.gen != gen {
				return
			}
			a.busy = false
			if err != nil {
				var apiErr *APIError
				if errors.As(err, &apiErr) && apiErr.Code == "BPJS_INACTIVE" && !a.fallbackActive {
					a.bpjsInactiveAttempts++
					a.errMsg = errorText(err)
					a.log.Event("queue BPJS nonaktif percobaan=%d", a.bpjsInactiveAttempts)
					return
				}
				// 409 ALREADY_REGISTERED is not a failure: the number is still
				// valid and is sent in the data.
				if errors.As(err, &apiErr) && apiErr.Code == "ALREADY_REGISTERED" {
					var existing QueueResult
					if json.Unmarshal(apiErr.Data, &existing) == nil {
						existing.SudahTerdaftar = true
						existing = *a.applyBPJSFallback(&existing)
						a.showTicket(&existing)
						a.log.Event("queue sudah terdaftar kode=%s", existing.Queue.Kode)
						return
					}
				}
				a.fail("queue", err)
				return
			}
			res = a.applyBPJSFallback(res)
			a.showTicket(res)
			a.log.Event("queue kode=%s poli=%s dokter=%s mode=%s fallback_nonaktif=%t",
				res.Queue.Kode, res.Poli.Nama, res.Dokter.NamaDokter, res.Mode, res.FallbackNonAktif)
		}
	})
}

func main() {
	// Preview is a development path: render PNG/PDF without opening the
	// kiosk window and without a physical printer.
	if len(os.Args) > 1 && os.Args[1] == "preview" {
		if err := runPreview(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	cfg, path, err := LoadConfig()
	if err != nil {
		log.Fatalf("konfigurasi: %v", err)
	}
	lg := NewLogger(filepath.Join(exeDir(), "log"))
	defer lg.Close()
	lg.Event("kiosk mulai config=%s mock=%t dry_run=%t server=%s", path, cfg.Mock, cfg.DryRun, cfg.ServerURL)
	// The effective card settings are logged because the exe folder wins over
	// the working folder: when a header comes out as the PUSKESMAS fallback,
	// this line names the config file and the value that was actually read.
	header := cfg.printPuskesmas()
	if header == "" {
		header = "PUSKESMAS (default)"
	}
	cut := "each"
	if cfg.Print.printCutAtEnd() {
		cut = "end"
	}
	lg.Event("kartu: header=%q printer=%q lebar=%d feed=%d feeddots=%d backfeed=%d potong=%s lokasi=%t",
		header, cfg.Print.PrinterName, cfg.Print.printWidthDots(),
		cfg.Print.printFeedLines(), cfg.Print.printFeedDots(),
		cfg.Print.printBackfeedDots(), cut, cfg.Print.ShowLokasi)

	var api apiClient = NewClient(cfg.ServerURL, cfg.APIKey)
	if cfg.Mock {
		api = newMockAPI()
		lg.Event("mode mock: data karangan, tidak menyentuh server")
	}
	// The Run entry is reconciled on every start, so moving the app folder or
	// unpacking a new zip repairs itself without a second step for staff.
	syncAutostart(cfg, winRegistry{}, exePath(), lg)
	a := newApp(cfg, lg, api)
	// Printing is off unless config.json names a printer. With it on, a dead
	// printer is a log line, not a failed registration.
	a.prn = printerFromConfig(cfg)
	if a.prn != nil {
		lg.Event("printer aktif: %s", a.prn)
	} else {
		lg.Event("printer mati: nomor hanya tampil di layar")
	}

	// The print API shares the kiosk's printer and config. It runs beside the
	// UI loop, so a client request never touches the MyGo window.
	if addr, err := cfg.printServerEnabled(); err != nil {
		log.Fatalf("print server: %v", err)
	} else if addr != "" {
		srv := newPrintServer(cfg, lg, a.prn)
		go func() {
			if err := runPrintServer(srv, addr, lg); err != nil {
				log.Fatalf("print server: %v", err)
			}
		}()
	}

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(kioskOptions(cfg, a.view))
		a.update = win.Update
		if !cfg.Windowed {
			win.OnClose(func(e *mygo.CloseEvent) { e.PreventDefault() })
		}
		// Window mode is switched from the Petugas dialog. The MyGo window can
		// only be touched from the UI goroutine, and dialog clicks do run there.
		if !cfg.Windowed {
			a.setFullscreen = func(v bool) { applyWindowMode(win, v) }
		}
		// Exit must always succeed. App.Exit ends the process directly without
		// asking a kiosk window that refuses to close.
		a.quit = func() {
			lg.Event("kiosk ditutup petugas")
			lg.Close()
			mygo.App.Exit(0)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
