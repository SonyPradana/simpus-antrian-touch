package main

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// testApp installs the mock and a file-less logger, so tests do not write
// logs to disk.
func testApp() *app {
	cfg := &Config{Mock: true, PoscheckID: "01"}
	return newApp(cfg, nil, newMockAPI())
}

// newTester installs the kiosk screens in a headless tester sized 1024x768.
// Without a window, network calls run inline inside the click.
func newTester(a *app) *ui.Tester {
	return ui.NewTester(a.view, 1024, 768)
}

func clickAll(t *testing.T, tt *ui.Tester, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := tt.Click(name); err != nil {
			t.Fatalf("click %q: %v (texts: %q)", name, err, tt.Texts())
		}
	}
}

// Main flow: existing patient, one doctor, number issued.
func TestRegistrationFlow(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")
	// Six-digit RM number: the mock treats it as a registered patient.
	clickAll(t, tt, "1", "2", "3", "4", "5", "6", "Cari")

	if !tt.HasText("Pasien Contoh") {
		t.Fatalf("confirmation screen does not show the name, texts: %q", tt.Texts())
	}
	clickAll(t, tt, "Ya, Ini Saya")
	clickAll(t, tt, "Poli Umum")
	clickAll(t, tt, "dr. Contoh Satu")

	if !tt.HasText("Periksa kembali") {
		t.Fatalf("summary screen did not appear, texts: %q", tt.Texts())
	}
	clickAll(t, tt, "Ambil Nomor Antrian")

	if a.screen != screenTicket {
		t.Fatalf("screen %d, want ticket", a.screen)
	}
	if !tt.HasText("A007") {
		t.Errorf("queue number is not shown, texts: %q", tt.Texts())
	}
	// registration mode is used because the patient exists and BPJS is active.
	if a.result == nil || a.result.Mode != "registration" {
		t.Errorf("mode %+v, want registration", a.result)
	}
}

// New patient: no identity, blank mode, single doctor auto-selected.
func TestBlankFlow(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Pasien Baru")
	clickAll(t, tt, "Poli Gigi")

	if a.screen != screenSummary {
		t.Fatalf("screen %d, want summary (a single doctor is chosen automatically)", a.screen)
	}
	clickAll(t, tt, "Ambil Nomor Antrian")

	if a.result == nil || a.result.Mode != "blank" {
		t.Fatalf("mode %+v, want blank", a.result)
	}
	// Blank mode must not carry identity: the server rejects it with 400.
	if a.result.Mode == "blank" && a.result.Patient != nil {
		t.Errorf("blank mode carries a patient: %+v", a.result.Patient)
	}
	if !tt.HasText("B007") {
		t.Errorf("queue number is not shown, texts: %q", tt.Texts())
	}
}

// The polyclinic grid is self-explanatory: every card carries its full name,
// so the old read-only legend is gone.
func TestPoliScreenHasNoLegend(t *testing.T) {
	a := testApp()
	tt := newTester(a)

	clickAll(t, tt, "Pasien Baru")
	if a.screen != screenPoli {
		t.Fatalf("screen %d, want poli", a.screen)
	}
	if !tt.HasText("Pilih Poliklinik") {
		t.Errorf("the poli heading is missing, texts: %q", tt.Texts())
	}
	for _, legend := range []string{
		"Klaster 2 · Ibu, Anak, Remaja",
		"Klaster 3 · Dewasa & Lansia",
		"Lintas Klaster · Gigi",
		"PKG · Semua usia",
	} {
		if tt.HasText(legend) {
			t.Errorf("legend text %q is still shown, texts: %q", legend, tt.Texts())
		}
	}
	if !tt.HasText("Poli Umum") {
		t.Errorf("the poli cards are missing, texts: %q", tt.Texts())
	}
}

// A patient can back out from the poli screen to the start screen without
// waiting for the timer.
func TestBackFromPoli(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Pasien Baru")
	clickAll(t, tt, "Kembali")

	if a.screen != screenHome {
		t.Errorf("screen %d, want home", a.screen)
	}
}

// The screen must return to start after 120 seconds without touch.
func TestIdleReset(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")
	if a.screen != screenIdentify {
		t.Fatalf("screen %d, want identify", a.screen)
	}

	// No warning before second 100.
	tt.Advance(99 * time.Second)
	if tt.HasText("Layar kembali ke awal dalam 20 detik") {
		t.Errorf("warning appeared too early, texts: %q", tt.Texts())
	}

	// A little after second 100: still on screen, countdown visible. One
	// extra second keeps the test independent of the frame clock, which can
	// trail the tester's clock while the text input's caret repaints.
	tt.Advance(2 * time.Second)
	if a.screen != screenIdentify {
		t.Fatalf("reset too early: screen %d", a.screen)
	}
	if !tt.HasText("Layar kembali ke awal dalam 20 detik") {
		t.Errorf("time warning is not shown, texts: %q", tt.Texts())
	}

	// Still before the reset, even though the warning is showing.
	tt.Advance(17 * time.Second)
	if a.screen != screenIdentify {
		t.Fatalf("reset too early: screen %d", a.screen)
	}

	tt.Advance(3 * time.Second)
	if a.screen != screenHome {
		t.Errorf("screen %d after 121 seconds, want home", a.screen)
	}
}

// Touch postpones the reset.
func TestTouchPostponesReset(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")
	tt.Advance(90 * time.Second)
	clickAll(t, tt, "1")
	tt.Advance(90 * time.Second)

	if a.screen != screenIdentify {
		t.Errorf("screen %d, want identify: a touch at second 90 postpones the reset", a.screen)
	}
	tt.Advance(31 * time.Second)
	if a.screen != screenHome {
		t.Errorf("screen %d after 121 idle seconds, want home", a.screen)
	}
}

// The Cari button is dead while the digits are not valid, so lookup does not
// send an empty or unknown-length identity to the server.
func TestSearchNeedsDigits(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")
	_ = tt.Click("Cari") // button is dead: the click has no effect
	if a.screen != screenIdentify {
		t.Fatalf("screen %d, want identify: Search must not run without digits", a.screen)
	}

	// Seven digits match no type.
	clickAll(t, tt, "1", "2", "3", "4", "5", "6", "7")
	_ = tt.Click("Cari")
	if a.screen != screenIdentify {
		t.Fatalf("screen %d, want identify: 7 digits are not an identity", a.screen)
	}

	// Six digits: RM number.
	clickAll(t, tt, "Hapus")
	clickAll(t, tt, "Cari")
	if a.screen != screenConfirm {
		t.Fatalf("screen %d, want confirm after 6 digits", a.screen)
	}
}

// ALREADY_REGISTERED (409) is not a failure: the number from the data still
// shows.
func TestAlreadyRegisteredIsSuccess(t *testing.T) {
	a := testApp()
	a.api = &alreadyRegisteredAPI{}
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Pasien Baru", "Poli Gigi", "Ambil Nomor Antrian")

	if a.screen != screenTicket {
		t.Fatalf("screen %d, want ticket: 409 must count as success", a.screen)
	}
	if !tt.HasText("B007") {
		t.Errorf("the old number is not shown, texts: %q", tt.Texts())
	}
	if !tt.HasText("sudah terdaftar") {
		t.Errorf("the already-registered note is not shown, texts: %q", tt.Texts())
	}
	if a.errMsg != "" {
		t.Errorf("errMsg terisi: %q", a.errMsg)
	}
}

// alreadyRegisteredAPI imitates a server that rejects a second registration.
type alreadyRegisteredAPI struct{ mockAPI }

func (m *alreadyRegisteredAPI) Queue(context.Context, QueueBody) (*QueueResult, error) {
	return nil, &APIError{
		Status: 409,
		Code:   "ALREADY_REGISTERED",
		Data:   []byte(`{"antrian":{"kode":"B007"},"poli":{"nama":"Poli Gigi"}}`),
	}
}

// inactiveBPJSAPI imitates an existing patient whose BPJS card always comes
// back inactive. The third press must stop asking for registration and take a
// blank/new number instead.
type inactiveBPJSAPI struct {
	mockAPI
	registrations int
	blanks        int
	lastBody      QueueBody
}

func (m *inactiveBPJSAPI) Queue(ctx context.Context, body QueueBody) (*QueueResult, error) {
	m.lastBody = body
	if body.Mode == "blank" {
		m.blanks++
		return m.mockAPI.Queue(ctx, body)
	}
	m.registrations++
	return nil, &APIError{
		Status:  422,
		Code:    "BPJS_INACTIVE",
		Message: "kepersertaan BPJS pasien tidak aktif",
	}
}

// The first two BPJS_INACTIVE answers stay on the summary with the existing
// error. The third press takes a blank number and the paper keeps the identity.
func TestBPJSInactiveFallsBackOnThirdAttempt(t *testing.T) {
	a := testApp()
	api := &inactiveBPJSAPI{}
	a.api = api
	tt := newTester(a)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3", "4", "5", "6",
		"Cari", "Ya, Ini Saya", "Poli Umum", "dr. Contoh Satu")

	clickAll(t, tt, "Ambil Nomor Antrian")
	if a.screen != screenSummary {
		t.Fatalf("screen %d, want summary after attempt 1", a.screen)
	}
	if api.registrations != 1 || api.blanks != 0 {
		t.Fatalf("registrations=%d blanks=%d, want 1/0 after attempt 1",
			api.registrations, api.blanks)
	}
	if !tt.HasText("Kartu BPJS tidak aktif") {
		t.Errorf("existing error text is missing, texts: %q", tt.Texts())
	}

	clickAll(t, tt, "Ambil Nomor Antrian")
	if a.screen != screenSummary {
		t.Fatalf("screen %d, want summary after attempt 2", a.screen)
	}
	if api.registrations != 2 || api.blanks != 0 {
		t.Fatalf("registrations=%d blanks=%d, want 2/0 after attempt 2",
			api.registrations, api.blanks)
	}

	clickAll(t, tt, "Ambil Nomor Antrian")
	if a.screen != screenTicket {
		t.Fatalf("screen %d, want ticket after attempt 3", a.screen)
	}
	if api.registrations != 2 || api.blanks != 1 {
		t.Errorf("registrations=%d blanks=%d, want 2/1 after attempt 3",
			api.registrations, api.blanks)
	}
	if a.result == nil || a.result.Mode != "blank" || !a.result.FallbackNonAktif {
		t.Fatalf("result %+v, want blank BPJS fallback", a.result)
	}
	if a.result.Patient == nil || a.result.Patient.Nama != "Pasien Contoh" {
		t.Errorf("paper identity %+v, want the saved lookup patient", a.result.Patient)
	}
	if a.result.BPJS == nil || a.result.BPJS.Aktif == nil || *a.result.BPJS.Aktif {
		t.Errorf("BPJS status %+v, want verified inactive", a.result.BPJS)
	}
	if a.errMsg != "" {
		t.Errorf("error still shown on the ticket: %q", a.errMsg)
	}

	// The blank request follows the server rule: no identity and no petugas.
	if api.lastBody.Mode != "blank" ||
		api.lastBody.NoRM != "" || api.lastBody.NIK != "" || api.lastBody.NoBPJS != "" ||
		api.lastBody.PetugasID != "" {
		t.Errorf("fallback body carries identity/staff: %+v", api.lastBody)
	}
	if api.lastBody.PoliID != "01" || api.lastBody.KodeDokter != "00001" || api.lastBody.PoscheckID != "01" {
		t.Errorf("fallback lost poli/doctor/poscheck: %+v", api.lastBody)
	}

	// The screen keeps the existing blank message; only the paper carries the
	// saved identity and the non-active note.
	if !tt.HasText("Pendaftaran data dilakukan di loket.") {
		t.Errorf("blank ticket note is missing, texts: %q", tt.Texts())
	}
	c := cardFromQueue(a.result, a.cfg, a.now)
	if c.Guarantor != "BPJS NON PBI FASKES LUAR (NONAKTIF)" {
		t.Errorf("guarantor %q, want the SIMPUS label with NONAKTIF", c.Guarantor)
	}
	if c.Variant != variantDetail || c.PatientName == "" {
		t.Errorf("fallback card %+v, want detail card with identity", c)
	}
}

// A success on the second attempt is a normal registration; it must not jump
// to the blank fallback.
type oneInactiveThenSuccessAPI struct {
	mockAPI
	calls int
}

func (m *oneInactiveThenSuccessAPI) Queue(ctx context.Context, body QueueBody) (*QueueResult, error) {
	m.calls++
	if body.Mode == "registration" && m.calls == 1 {
		return nil, &APIError{
			Status:  422,
			Code:    "BPJS_INACTIVE",
			Message: "kepersertaan BPJS pasien tidak aktif",
		}
	}
	return m.mockAPI.Queue(ctx, body)
}

func TestBPJSInactiveRetryCanStillRegister(t *testing.T) {
	a := testApp()
	api := &oneInactiveThenSuccessAPI{}
	a.api = api
	tt := newTester(a)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3", "4", "5", "6",
		"Cari", "Ya, Ini Saya", "Poli Umum", "dr. Contoh Satu")

	clickAll(t, tt, "Ambil Nomor Antrian")
	if a.screen != screenSummary || a.errMsg == "" {
		t.Fatalf("screen %d err %q, want summary with the BPJS error", a.screen, a.errMsg)
	}

	clickAll(t, tt, "Ambil Nomor Antrian")
	if a.screen != screenTicket {
		t.Fatalf("screen %d, want ticket after a successful retry", a.screen)
	}
	if a.result == nil || a.result.Mode != "registration" || a.result.FallbackNonAktif {
		t.Fatalf("result %+v, want a normal registration on retry", a.result)
	}
	if a.fallbackActive {
		t.Error("a successful retry must not leave the fallback armed")
	}
}

// A new identity starts a fresh attempt sequence.
func TestBPJSInactiveAttemptsResetOnNewSearch(t *testing.T) {
	a := testApp()
	a.bpjsInactiveAttempts = maxBPJSInactiveAttempts
	a.fallbackActive = true
	a.fallbackPatient = &Patient{Nama: "Pasien Lama"}
	a.digits = "123456"

	a.search()

	if a.bpjsInactiveAttempts != 0 || a.fallbackActive || a.fallbackPatient != nil {
		t.Errorf("fallback state survived a new search: attempts=%d active=%t patient=%+v",
			a.bpjsInactiveAttempts, a.fallbackActive, a.fallbackPatient)
	}
}

// Staff dialog: Batal means stay on screen, Keluar closes the app.
func TestStaffDialogCancelAndQuit(t *testing.T) {
	a := testApp()
	quit := 0
	a.quit = func() { quit++ }
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Petugas")
	if !tt.HasText("Menu Petugas") {
		t.Fatalf("staff dialog did not appear, texts: %q", tt.Texts())
	}

	// Batal: the app stays alive.
	clickAll(t, tt, "Batal")
	if quit != 0 {
		t.Errorf("Cancel closed the app")
	}
	if a.staffOpen {
		t.Errorf("dialog is still open after Cancel")
	}

	// Keluar: quit is called.
	clickAll(t, tt, "Petugas", "Keluar")
	if quit != 1 {
		t.Errorf("quit called %d times, want 1", quit)
	}
}

// One button serves both directions: leave full screen, and enter it again.
// The dialog stays open so the label can be read right after the press.
func TestStaffDialogTogglesWindowMode(t *testing.T) {
	a := testApp()
	var got []bool
	a.setFullscreen = func(v bool) { got = append(got, v) }
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Petugas")
	if !tt.HasText("Tampilan: Layar penuh") {
		t.Fatalf("full-screen status is not shown, texts: %q", tt.Texts())
	}

	clickAll(t, tt, "Pakai jendela biasa")
	if len(got) != 1 || got[0] {
		t.Fatalf("window was not unlocked: %v", got)
	}
	if !a.staffOpen {
		t.Error("dialog closed after the mode switch: staff lose their context")
	}
	if !tt.HasText("Tampilan: Jendela biasa") {
		t.Fatalf("status did not change, texts: %q", tt.Texts())
	}

	// Back to full screen from the same dialog.
	clickAll(t, tt, "Kembali ke layar penuh")
	if len(got) != 2 || !got[1] {
		t.Fatalf("window was not locked again: %v", got)
	}
	if !tt.HasText("Tampilan: Layar penuh") {
		t.Fatalf("status did not revert, texts: %q", tt.Texts())
	}
}

// windowed: true means the window is already normal; the mode switch button
// only confuses because it changes nothing.
func TestStaffDialogHidesWindowModeWhenWindowed(t *testing.T) {
	a := newApp(&Config{Mock: true, Windowed: true}, nil, newMockAPI())
	a.setFullscreen = func(bool) { t.Error("setFullscreen called in windowed mode") }
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Petugas")
	if tt.HasText("Tampilan:") {
		t.Errorf("mode-switch button appeared in windowed mode, texts: %q", tt.Texts())
	}
	if !tt.HasText("Menu Petugas") {
		t.Error("staff dialog is gone")
	}
}

// The identity box has focus from the start, so a patient or staff member with
// a keyboard can type a number and press Enter instead of aiming at Cari.
func TestEnterStartsSearch(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")
	tt.Type("123456")
	tt.Key(0, ui.KeyEnter)

	if a.screen != screenConfirm {
		t.Fatalf("screen %d, want confirm after Enter with 6 digits (err %q)", a.screen, a.errMsg)
	}
	if a.digits != "123456" {
		t.Errorf("digits %q, want the typed number", a.digits)
	}
}

// Enter must follow the same rule as Cari: an identity length that matches no
// type does not reach the server.
func TestEnterDoesNotSearchInvalidLength(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")
	tt.Type("1234567")
	tt.Key(0, ui.KeyEnter)

	if a.screen != screenIdentify {
		t.Fatalf("screen %d, want identify: 7 digits are not an identity", a.screen)
	}
}

// Batal is one tap back to the start, from any step in the flow, and it throws
// away a half-finished identity.
func TestCancelResetsFromFlow(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3")
	clickAll(t, tt, "Batal")
	if a.screen != screenHome {
		t.Fatalf("screen %d, want home after Batal", a.screen)
	}
	if a.digits != "" {
		t.Errorf("digits %q, want empty after Batal", a.digits)
	}

	// Same from the confirmation screen, after a successful lookup.
	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3", "4", "5", "6", "Cari")
	if a.screen != screenConfirm {
		t.Fatalf("screen %d, want confirm", a.screen)
	}
	clickAll(t, tt, "Batal")
	if a.screen != screenHome {
		t.Fatalf("screen %d, want home after Batal on confirm", a.screen)
	}
}

// Back from confirmation keeps the number so the patient can fix one digit
// instead of starting over.
func TestBackFromConfirmKeepsDigits(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3", "4", "5", "6", "Cari")
	clickAll(t, tt, "Bukan Saya")

	if a.screen != screenIdentify {
		t.Fatalf("screen %d, want identify", a.screen)
	}
	if a.digits != "123456" {
		t.Errorf("digits %q, want the number kept", a.digits)
	}

	// The kept number can be sent again without retyping.
	clickAll(t, tt, "Cari")
	if a.screen != screenConfirm {
		t.Fatalf("screen %d, want confirm after Cari", a.screen)
	}
}

// An existing patient who backs out of the polyclinic list returns to the
// confirmation screen, not to a blank identity box.
func TestBackFromPoliKeepsIdentity(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3", "4", "5", "6", "Cari", "Ya, Ini Saya")
	if a.screen != screenPoli {
		t.Fatalf("screen %d, want poli", a.screen)
	}
	clickAll(t, tt, "Kembali")
	if a.screen != screenConfirm {
		t.Fatalf("screen %d, want confirm: identity is still in use", a.screen)
	}
	if !tt.HasText("Pasien Contoh") {
		t.Errorf("confirmation lost the patient, texts: %q", tt.Texts())
	}
}

// The confirmation screen shows the guarantee stored in SIMPUS, not the
// unverified-BPJS message that used to appear when pcare=false.
func TestConfirmationShowsDatabaseGuarantee(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "1", "2", "3", "4", "5", "6", "Cari")

	if !tt.HasText("Jaminan Kesehatan") {
		t.Errorf("guarantee label is missing, texts: %q", tt.Texts())
	}
	if !tt.HasText("BPJS NON PBI FASKES LUAR") {
		t.Errorf("guarantee from the patient record is missing, texts: %q", tt.Texts())
	}
	if tt.HasText("BPJS belum") {
		t.Errorf("the old unverified-BPJS text is still shown, texts: %q", tt.Texts())
	}
}

// Batal and the primary action sit in the same place on every screen: Batal
// far left, primary far right, with a large gap between them.
func TestActionBarHasConsistentPlace(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")
	identCancel, ok := tt.Find("Batal")
	if !ok {
		t.Fatal("Batal is missing on the identity screen")
	}
	identPrimary, ok := tt.Find("Cari")
	if !ok {
		t.Fatal("Cari is missing on the identity screen")
	}

	clickAll(t, tt, "1", "2", "3", "4", "5", "6", "Cari")
	confirmCancel, ok := tt.Find("Batal")
	if !ok {
		t.Fatal("Batal is missing on the confirmation screen")
	}
	confirmBack, ok := tt.Find("Bukan Saya")
	if !ok {
		t.Fatal("Bukan Saya is missing on the confirmation screen")
	}
	confirmPrimary, ok := tt.Find("Ya, Ini Saya")
	if !ok {
		t.Fatal("Ya, Ini Saya is missing on the confirmation screen")
	}

	if abs(identCancel.X-confirmCancel.X) > 2 || abs(identCancel.Y-confirmCancel.Y) > 2 {
		t.Errorf("Batal moved between screens: identity %+v, confirm %+v", identCancel, confirmCancel)
	}
	if abs(identCancel.Y-confirmBack.Y) > 2 {
		t.Errorf("Batal and back are not on the same row: %+v vs %+v", identCancel, confirmBack)
	}
	if identCancel.X >= identPrimary.X {
		t.Errorf("Batal is not left of the primary action: %+v vs %+v", identCancel, identPrimary)
	}
	if confirmPrimary.X <= confirmBack.X+confirmBack.W {
		t.Errorf("primary action is not right of the secondary action: %+v vs %+v", confirmPrimary, confirmBack)
	}
	gap := identPrimary.X - (identCancel.X + identCancel.W)
	if gap < 160 {
		t.Errorf("Batal is too close to the primary action: gap %.0f", gap)
	}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// Staff with a keyboard can use Ctrl+Alt+Q, without touching the screen.
func TestStaffShortcut(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	tt.Key(ui.Ctrl|ui.Alt, ui.KeyQ)
	if !a.staffOpen {
		t.Fatal("Ctrl+Alt+Q did not open the staff dialog")
	}
	if !tt.HasText("Menu Petugas") {
		t.Fatalf("staff dialog did not appear, texts: %q", tt.Texts())
	}
}

// The idle timer must not reset the screen while the staff dialog is open.
func TestStaffDialogStopsIdleReset(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)

	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS", "Petugas")
	if !a.staffOpen {
		t.Fatal("dialog did not open")
	}

	tt.Advance(idleTimeout * 2)
	if a.screen != screenIdentify {
		t.Errorf("screen %d, want identify: the staff dialog must hold the reset", a.screen)
	}
}
