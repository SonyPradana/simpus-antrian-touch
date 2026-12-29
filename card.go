package main

import (
	"fmt"
	"strings"
	"time"
)

// sheetKind selects which of the two sheets in one job is being drawn.
type sheetKind int

const (
	sheetPatient sheetKind = iota
	sheetStaff
)

func (s sheetKind) String() string {
	if s == sheetStaff {
		return "petugas"
	}
	return "pasien"
}

// cardData is everything printed on one queue card. It is built once from a
// QueueResult and then rendered twice, so the patient and staff sheets can
// never disagree about the number.
type cardData struct {
	Code     string
	Faskes   string
	Room     string
	Doctor   string
	Location string
	Date     string
	Time     string
	// TimeDetail is the same clock with seconds, used by the detail card.
	TimeDetail  string
	PatientName string
	BirthDate   string
	Age         string
	NoRM        string
	// Alamat is the domicile address from patients.alamat. It is shown only
	// on the detail card, never on the compact queue-only card.
	Alamat string
	// ShowLocation is print.show_lokasi. The location value is always mapped
	// so the row can be switched back on, but it is only drawn when this is
	// true. Default false.
	ShowLocation bool
	// Guarantor is patient.jenis_pasien from SIMPUS, trimmed and uppercased
	// for readability. An empty value prints UMUM. A verified inactive BPJS
	// card adds a NONAKTIF note. The screen keeps its own formatting through
	// guaranteeOf; this field is only for paper.
	Guarantor string
	Waiting   int
	Blank     bool
	// FallbackNonAktif marks a blank queue taken after repeated BPJS_INACTIVE
	// answers. The queue is still blank/new, but the paper keeps the saved
	// patient identity and prints an extra counter note.
	FallbackNonAktif bool
	Sample           bool
	DryRun           bool
	Registered       bool
	PrintedAt        time.Time
	// Variant is chosen from the data, never from config: a real patient
	// gets the detail card, everyone else gets the compact queue-only card.
	Variant cardVariant
}

// cardFromQueue maps the API response onto the card. Missing values are left
// empty rather than invented; the renderer simply omits the row.
func cardFromQueue(res *QueueResult, cfg *Config, now time.Time) cardData {
	c := cardData{PrintedAt: now, Variant: variantCompact}
	if res == nil {
		return c
	}

	c.Code = strings.TrimSpace(res.Queue.Kode)
	c.Room = strings.TrimSpace(res.Poli.Nama)
	c.Doctor = strings.TrimSpace(res.Dokter.NamaDokter)
	c.Date = formatCardDate(res.Queue.Tanggal, now)
	c.Time, c.TimeDetail = formatCardTime(res.Queue.Waktu, now)
	c.Waiting = res.Queue.MenungguAhead
	c.DryRun = res.DryRun
	c.Registered = res.SudahTerdaftar
	c.Blank = res.Mode == "blank"
	c.FallbackNonAktif = res.FallbackNonAktif

	// LOKASI is the server's poscheck name (Puskesmas Induk, PKD Keji, ...).
	// The BPJS provider is not a location and must not be used here.
	c.Location = strings.TrimSpace(res.Lokasi)
	if c.Location == "" && cfg != nil {
		c.Location = strings.TrimSpace(cfg.PoscheckID)
	}

	// The header is local deployment data only. Never use the BPJS provider
	// name: the server's `bpjs.nama_provider` is the faskes that issued the
	// BPJS card, not this puskesmas.
	if cfg != nil {
		c.Faskes = cfg.printPuskesmas()
		c.ShowLocation = cfg.Print.ShowLokasi
	}
	if c.Faskes == "" {
		c.Faskes = "PUSKESMAS"
	}

	if res.Patient != nil {
		c.PatientName = strings.ToUpper(strings.TrimSpace(res.Patient.Nama))
		c.BirthDate = formatCardDate(res.Patient.TanggalLahir, time.Time{})
		c.Age = ageText(res.Patient.TanggalLahir, res.Queue.Tanggal, now)
		c.NoRM = formatRM(res.Patient.NoRM)
		c.Alamat = strings.TrimSpace(res.Patient.Alamat)
	}

	if c.Blank && !c.FallbackNonAktif {
		// A new patient has no data yet. The compact card deliberately has
		// no patient section at all; identity is completed at the counter.
		c.PatientName, c.BirthDate, c.Age, c.NoRM, c.Alamat, c.Guarantor = "", "", "", "", "", ""
	} else {
		c.Guarantor = printedGuarantee(res.Patient, res.BPJS)
	}

	// Detail only when the server really returned an existing patient. A
	// blank queue, a fallback without a patient, or an incomplete result all
	// become the compact queue-only card. The BPJS fallback is the exception:
	// its saved identity is the only link between the blank number and the
	// patient at the counter.
	if (!c.Blank || c.FallbackNonAktif) && res.Patient != nil && c.PatientName != "" {
		c.Variant = variantDetail
	}
	return c
}

// sampleCard is the card printed by the staff "Tes cetak" button. It uses
// the same layout as a real card but is marked CONTOH on both sheets.
func sampleCard(cfg *Config, now time.Time) cardData {
	c := cardData{
		Code:        "A017",
		Faskes:      cfg.printPuskesmas(),
		Room:        "Poli Umum",
		Doctor:      "dr. Contoh Nama",
		Location:    "Puskesmas Induk",
		Date:        formatCardDate("2026-11-24", now),
		Time:        "08.14",
		TimeDetail:  "08.14.32",
		PatientName: "SUPARMAN WIJAYA",
		BirthDate:   "12 Mei 1948",
		Age:         "78 tahun",
		NoRM:        "0012345",
		Alamat:      "Dusun Keji RT 02 RW 03, Desa Keji",
		Guarantor:   "BPJS PBI FASKES LUAR",
		Waiting:     3,
		Sample:      true,
		PrintedAt:   now,
		Variant:     variantDetail,
	}
	if cfg != nil {
		c.ShowLocation = cfg.Print.ShowLokasi
	}
	return c
}

// guaranteeOf prefers the raw patient type from SIMPUS, because that is what
// staff read at the counter: "BPJS NON PBI FASKES LUAR", not just "BPJS". The
// BPJS API's jenis_peserta is a fallback for older queue payloads, and the
// final BPJS/UMUM values keep a card useful when neither source is present.
func guaranteeOf(p *Patient, b *BPJSStatus) string {
	jenis := ""
	if p != nil {
		jenis = strings.TrimSpace(p.JenisPasien)
	}
	if jenis == "" && b != nil {
		jenis = strings.TrimSpace(b.JenisPeserta)
	}

	isBPJS := (p != nil && p.IsBPJS) || (b != nil && b.IsBPJS)
	if jenis == "" {
		if !isBPJS {
			return "UMUM"
		}
		jenis = "BPJS"
	}
	if bpjsInactive(p, b) {
		return jenis + " (NONAKTIF)"
	}
	return jenis
}

// printedGuarantee formats the JAMINAN row for paper. It deliberately differs
// from guaranteeOf: the screen keeps showing SIMPUS data as returned, while the
// paper uses the same patient.jenis_pasien value trimmed and uppercased for
// readability. SIMPUS may have more than the two common PBI labels, so no
// whitelist or normalization table is used. An empty value becomes UMUM, and a
// verified inactive BPJS card keeps the NONAKTIF note.
func printedGuarantee(p *Patient, b *BPJSStatus) string {
	if p == nil {
		return "UMUM"
	}
	jenis := strings.TrimSpace(p.JenisPasien)
	if jenis == "" {
		if bpjsInactive(p, b) {
			return "BPJS (NONAKTIF)"
		}
		return "UMUM"
	}
	label := strings.ToUpper(jenis)
	if bpjsInactive(p, b) {
		label += " (NONAKTIF)"
	}
	return label
}

// bpjsInactive is true only when the BPJS check ran and said the card is
// inactive. A patient without BPJS participation never gets the note, even if
// a status object happens to be present.
func bpjsInactive(p *Patient, b *BPJSStatus) bool {
	if b == nil || b.Aktif == nil || *b.Aktif {
		return false
	}
	return (p != nil && p.IsBPJS) || b.IsBPJS
}

var monthID = [...]string{
	"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun",
	"Jul", "Agu", "Sep", "Okt", "Nov", "Des",
}

// parseCardDate accepts the formats the server and the kiosk already use.
func parseCardDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{
		"2006-01-02",
		"02-01-2006",
		"2006/01/02",
		"02/01/2006",
		"2006-01-02 15:04:05",
		time.RFC3339,
	} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func formatCardDate(s string, fallback time.Time) string {
	t, ok := parseCardDate(s)
	if !ok {
		t = fallback
	}
	if t.IsZero() {
		return ""
	}
	return fmt.Sprintf("%02d %s %d", t.Day(), monthID[t.Month()], t.Year())
}

// formatCardTime returns the compact clock and the detail clock with seconds.
// The server sends "YYYY-MM-DD HH:MM:SS". Older data may have only HH:MM; in
// that case the print clock supplies the seconds, so two patients registered
// in the same minute still differ on the detail card.
func formatCardTime(s string, fallback time.Time) (short, detailed string) {
	t, hasSeconds, ok := parseCardTime(s)
	if !ok {
		t = fallback
		hasSeconds = !fallback.IsZero()
	}
	if t.IsZero() {
		return "", ""
	}
	if !hasSeconds && !fallback.IsZero() {
		t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(),
			fallback.Second(), 0, t.Location())
	}
	return t.Format("15.04"), t.Format("15.04.05")
}

// parseCardTime accepts the timestamp and clock formats the server and the
// kiosk already use. hasSeconds says whether the input carried seconds.
func parseCardTime(s string) (t time.Time, hasSeconds, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false, false
	}
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		time.RFC3339,
		"15:04:05",
		"15.04.05",
	} {
		if parsed, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return parsed, true, true
		}
	}
	for _, layout := range []string{
		"2006-01-02 15:04",
		"15:04",
		"15.04",
	} {
		if parsed, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return parsed, false, true
		}
	}
	return time.Time{}, false, false
}

// ageText counts full years at the queue date, not at print time.
func ageText(dob, queueDate string, now time.Time) string {
	birth, ok := parseCardDate(dob)
	if !ok {
		return ""
	}
	ref, ok := parseCardDate(queueDate)
	if !ok {
		ref = now
	}
	if ref.IsZero() || ref.Before(birth) {
		return ""
	}
	years := ref.Year() - birth.Year()
	if ref.Month() < birth.Month() ||
		(ref.Month() == birth.Month() && ref.Day() < birth.Day()) {
		years--
	}
	if years < 0 {
		return ""
	}
	return fmt.Sprintf("%d tahun", years)
}

// ageDetailText is the full age for the identity confirmation screen:
// calendar years, months, and days at the reference time (the kiosk's local
// clock). Zero units are left out, but a baby born today still shows "0 hari".
// A future or invalid birth date has no age yet. Month ends are clamped, so a
// 29 February or 31st birthday never overflows into the next month.
func ageDetailText(dob string, now time.Time) string {
	birth, ok := parseCardDate(dob)
	if !ok || now.IsZero() {
		return ""
	}
	by, bm, bd := birth.Date()
	ry, rm, rd := now.Date()
	at := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	}
	today := at(ry, rm, rd)
	if at(by, bm, bd).After(today) {
		return ""
	}

	// monthsAfter is the anniversary of the original birth day, shifted by n
	// calendar months. The day is clamped to the end of a shorter month.
	monthsAfter := func(year, n int) time.Time {
		total := int(bm) - 1 + n
		y := year + total/12
		m := time.Month(total%12 + 1)
		d := bd
		if last := at(y, m+1, 0).Day(); d > last {
			d = last
		}
		return at(y, m, d)
	}

	years := ry - by
	if monthsAfter(by+years, 0).After(today) {
		years--
	}
	months := 0
	for months < 11 && !monthsAfter(by+years, months+1).After(today) {
		months++
	}
	days := int(today.Sub(monthsAfter(by+years, months)) / (24 * time.Hour))

	parts := make([]string, 0, 3)
	if years > 0 {
		parts = append(parts, fmt.Sprintf("%d tahun", years))
	}
	if months > 0 {
		parts = append(parts, fmt.Sprintf("%d bulan", months))
	}
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d hari", days))
	}
	if len(parts) == 0 {
		return "0 hari"
	}
	return strings.Join(parts, " ")
}

// formatRM keeps only the digits. Staff asked for the plain number on the
// card: 0012345, not the old 00-12-345 grouping.
func formatRM(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}
