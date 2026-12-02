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
	// Guarantor is "BPJS", "BPJS (nonaktif)", "UMUM", or empty in blank mode.
	Guarantor  string
	Waiting    int
	Blank      bool
	Sample     bool
	DryRun     bool
	Registered bool
	PrintedAt  time.Time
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

	// LOKASI is the BPJS faskes name (Puskesmas Induk, PKD Keji, ...). When
	// the patient has no BPJS provider, the configured poscheck id is the
	// fallback staff asked for.
	if res.BPJS != nil {
		c.Location = strings.TrimSpace(res.BPJS.NamaProvider)
	}
	if c.Location == "" && cfg != nil {
		c.Location = strings.TrimSpace(cfg.PoscheckID)
	}

	// The header must show the real faskes, not just PUSKESMAS. A deployment
	// may override it; otherwise use the BPJS provider name, then the
	// server's location name. The renderer keeps PUSKESMAS as the last resort.
	if cfg != nil {
		c.Faskes = cfg.printFaskes()
	}
	if c.Faskes == "" && res.BPJS != nil {
		c.Faskes = strings.TrimSpace(res.BPJS.NamaProvider)
	}
	if c.Faskes == "" {
		c.Faskes = strings.TrimSpace(res.Lokasi)
	}
	if c.Faskes == "" {
		c.Faskes = "PUSKESMAS"
	}

	if res.Patient != nil {
		c.PatientName = strings.ToUpper(strings.TrimSpace(res.Patient.Nama))
		c.BirthDate = formatCardDate(res.Patient.TanggalLahir, time.Time{})
		c.Age = ageText(res.Patient.TanggalLahir, res.Queue.Tanggal, now)
		c.NoRM = formatRM(res.Patient.NoRM)
	}

	if c.Blank {
		// A new patient has no data yet. The compact card deliberately has
		// no patient section at all; identity is completed at the counter.
		c.PatientName, c.BirthDate, c.Age, c.NoRM, c.Guarantor = "", "", "", "", ""
	} else {
		c.Guarantor = guaranteeOf(res.Patient, res.BPJS)
	}

	// Detail only when the server really returned an existing patient. A
	// blank queue, a fallback without a patient, or an incomplete result all
	// become the compact queue-only card.
	if !c.Blank && res.Patient != nil && c.PatientName != "" {
		c.Variant = variantDetail
	}
	return c
}

// sampleCard is the card printed by the staff "Tes cetak" button. It uses
// the same layout as a real card but is marked CONTOH on both sheets.
func sampleCard(cfg *Config, now time.Time) cardData {
	return cardData{
		Code:        "A017",
		Faskes:      cfg.printFaskes(),
		Room:        "Poli Umum",
		Doctor:      "dr. Contoh Nama",
		Location:    "Puskesmas Induk",
		Date:        formatCardDate("2026-11-24", now),
		Time:        "08.14",
		TimeDetail:  "08.14.32",
		PatientName: "SUPARMAN WIJAYA",
		BirthDate:   "12 Mei 1948",
		Age:         "78 tahun",
		NoRM:        "00-12-345",
		Guarantor:   "BPJS",
		Waiting:     3,
		Sample:      true,
		PrintedAt:   now,
		Variant:     variantDetail,
	}
}

// guaranteeOf follows the BPJS data already fetched by the server at lookup
// or queue time. A new patient is UMUM; an existing BPJS patient whose card is
// inactive keeps the BPJS label with a note, so staff can see why it failed.
func guaranteeOf(p *Patient, b *BPJSStatus) string {
	isBPJS := (p != nil && p.IsBPJS) || (b != nil && b.IsBPJS)
	if !isBPJS {
		return "UMUM"
	}
	if b != nil && b.Aktif != nil && !*b.Aktif {
		return "BPJS (nonaktif)"
	}
	return "BPJS"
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

// formatRM groups a medical record number for reading: 2-2-rest, so
// 000123 becomes 00-01-23 and 0012345 becomes 00-12-345.
func formatRM(s string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
	if digits == "" {
		return ""
	}
	var parts []string
	for len(digits) > 3 {
		parts = append(parts, digits[:2])
		digits = digits[2:]
	}
	parts = append(parts, digits)
	return strings.Join(parts, "-")
}
