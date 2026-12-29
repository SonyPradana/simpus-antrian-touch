package main

import (
	"bytes"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakePrinter records what would have been printed. Errors are configurable so
// the non-blocking behaviour can be tested without a real printer.
type fakePrinter struct {
	name   string
	jobs   [][]byte
	copies []int
	err    error
	calls  int
}

func (f *fakePrinter) String() string {
	if f.name == "" {
		return "printer tes"
	}
	return f.name
}

func (f *fakePrinter) Print(job []byte, copies int) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	f.jobs = append(f.jobs, append([]byte(nil), job...))
	f.copies = append(f.copies, copies)
	return nil
}

func ticketResult() *QueueResult {
	return &QueueResult{
		Mode:   "registration",
		Poli:   Poli{ID: "01", Nama: "Poli Umum"},
		Dokter: Doctor{KodeDokter: "00001", NamaDokter: "dr. Ani"},
		Queue:  Queue{Kode: "A007", Tanggal: "2026-11-18", MenungguAhead: 3},
		Lokasi: "Puskesmas Lerep",
		Patient: &Patient{
			NoRM: "000123",
			Nama: "Siti Rahayu",
		},
	}
}

func hasText(texts []string, want string) bool {
	for _, s := range texts {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

func TestCardFromQueueMapsFacts(t *testing.T) {
	res := ticketResult()
	res.Queue.Waktu = "2026-11-18 09:30:42"
	res.BPJS = &BPJSStatus{IsBPJS: true, NamaProvider: "Lerep"}
	res.Patient.IsBPJS = true
	now := time.Date(2026, 11, 18, 9, 30, 0, 0, time.Local)
	c := cardFromQueue(res, &Config{Print: PrintConfig{Puskesmas: "UPTD PUSKESMAS LEREP"}}, now)

	if c.Code != "A007" || c.Room != "Poli Umum" || c.Doctor != "dr. Ani" {
		t.Fatalf("card facts wrong: %+v", c)
	}
	if c.Faskes != "UPTD PUSKESMAS LEREP" {
		t.Errorf("faskes %q, want the local config name", c.Faskes)
	}
	if c.Location != "Puskesmas Lerep" {
		t.Errorf("location %q, want the server poscheck name", c.Location)
	}
	if c.Date != "18 Nov 2026" {
		t.Errorf("date %q, want 18 Nov 2026", c.Date)
	}
	if c.Time != "09.30" || c.TimeDetail != "09.30.42" {
		t.Errorf("times %q/%q, want 09.30/09.30.42", c.Time, c.TimeDetail)
	}
	if c.NoRM != "000123" {
		t.Errorf("no RM %q, want the plain digits 000123", c.NoRM)
	}
	if c.Guarantor != "UMUM" {
		t.Errorf("guarantor %q, want UMUM when SIMPUS has no patient type", c.Guarantor)
	}
	if c.Variant != variantDetail {
		t.Errorf("variant %v, want detail", c.Variant)
	}
}

func TestCardMapsAddressAndPrintedGuarantee(t *testing.T) {
	res := ticketResult()
	res.Patient.Alamat = "Dusun Keji RT 02 RW 03, Desa Keji"
	res.Patient.JenisPasien = "Bpjs Non Pbi Faskes Luar"
	res.Patient.IsBPJS = true
	res.BPJS = &BPJSStatus{IsBPJS: true, JenisPeserta: "PBI"}
	c := cardFromQueue(res, &Config{}, time.Now())

	if c.Alamat != res.Patient.Alamat {
		t.Errorf("alamat %q, want %q", c.Alamat, res.Patient.Alamat)
	}
	if c.Guarantor != "BPJS NON PBI FASKES LUAR" {
		t.Errorf("guarantor %q, want the SIMPUS type uppercased", c.Guarantor)
	}
	if guaranteeOf(res.Patient, res.BPJS) != "Bpjs Non Pbi Faskes Luar" {
		t.Error("screen guarantee must keep the SIMPUS value as returned")
	}
}

func TestCardHeaderUsesConfigOnly(t *testing.T) {
	res := ticketResult()
	res.Lokasi = "PKD KEJI"
	res.BPJS = &BPJSStatus{NamaProvider: "Lerep"}

	c := cardFromQueue(res, &Config{Print: PrintConfig{Puskesmas: "  UPTD PUSKESMAS LEREP  "}}, time.Now())
	if c.Faskes != "UPTD PUSKESMAS LEREP" {
		t.Errorf("puskesmas %q, want trimmed config name", c.Faskes)
	}

	c = cardFromQueue(res, &Config{Print: PrintConfig{Faskes: "  Puskesmas Legacy  "}}, time.Now())
	if c.Faskes != "Puskesmas Legacy" {
		t.Errorf("legacy faskes %q, want trimmed alias", c.Faskes)
	}

	// BPJS provider and server location are not header fallbacks.
	c = cardFromQueue(res, &Config{}, time.Now())
	if c.Faskes != "PUSKESMAS" {
		t.Errorf("faskes %q, want PUSKESMAS even with BPJS data", c.Faskes)
	}
}

func TestCardLocationFallsBackToPoscheck(t *testing.T) {
	res := ticketResult()
	res.Lokasi = ""
	res.BPJS = &BPJSStatus{NamaProvider: "Lerep"}
	c := cardFromQueue(res, &Config{PoscheckID: "PKD-KEJI"}, time.Now())
	if c.Location != "PKD-KEJI" {
		t.Errorf("location %q, want poscheck fallback", c.Location)
	}
}

func TestCardVariantIsAutomatic(t *testing.T) {
	cases := []struct {
		name string
		res  func() *QueueResult
		want cardVariant
	}{
		{
			name: "existing patient",
			res:  ticketResult,
			want: variantDetail,
		},
		{
			name: "blank new patient",
			res: func() *QueueResult {
				res := ticketResult()
				res.Mode = "blank"
				res.Patient = nil
				return res
			},
			want: variantCompact,
		},
		{
			name: "blank BPJS fallback keeps saved identity",
			res: func() *QueueResult {
				res := ticketResult()
				res.Mode = "blank"
				res.FallbackNonAktif = true
				return res
			},
			want: variantDetail,
		},
		{
			name: "registration without patient",
			res: func() *QueueResult {
				res := ticketResult()
				res.Patient = nil
				return res
			},
			want: variantCompact,
		},
		{
			name: "patient without name",
			res: func() *QueueResult {
				res := ticketResult()
				res.Patient = &Patient{NoRM: "000123"}
				return res
			},
			want: variantCompact,
		},
		{
			name: "unknown fallback mode",
			res: func() *QueueResult {
				res := ticketResult()
				res.Mode = ""
				res.Patient = nil
				return res
			},
			want: variantCompact,
		},
	}
	for _, tc := range cases {
		got := cardFromQueue(tc.res(), &Config{}, time.Now()).Variant
		if got != tc.want {
			t.Errorf("%s: variant %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCardBlankHasNoPatientData(t *testing.T) {
	res := ticketResult()
	res.Mode = "blank"
	res.Patient = nil
	res.BPJS = nil
	c := cardFromQueue(res, &Config{PoscheckID: "01"}, time.Now())
	if c.PatientName != "" || c.NoRM != "" || c.Guarantor != "" {
		t.Errorf("blank card carries patient data: %+v", c)
	}
	if !c.Blank {
		t.Error("blank card is not marked blank")
	}
	if c.Variant != variantCompact {
		t.Errorf("blank card variant %v, want compact", c.Variant)
	}
}

// After repeated BPJS_INACTIVE answers the queue is blank, but the paper must
// still identify the patient and make the non-active/new-number state explicit.
func TestCardBPJSFallbackKeepsIdentity(t *testing.T) {
	res := ticketResult()
	res.Mode = "blank"
	res.FallbackNonAktif = true
	res.Patient.JenisPasien = "BPJS PBI FASKES LUAR"
	res.Patient.IsBPJS = true
	inactive := false
	res.BPJS = &BPJSStatus{IsBPJS: true, Terverifikasi: true, Aktif: &inactive}

	c := cardFromQueue(res, &Config{PoscheckID: "01"}, time.Now())
	if !c.Blank || !c.FallbackNonAktif {
		t.Errorf("card flags blank=%t fallback=%t, want true/true", c.Blank, c.FallbackNonAktif)
	}
	if c.Variant != variantDetail {
		t.Errorf("variant %v, want detail so identity is printed", c.Variant)
	}
	if c.PatientName != "SITI RAHAYU" || c.NoRM != "000123" || c.Alamat != "" {
		t.Errorf("saved identity not mapped: %+v", c)
	}
	if c.Guarantor != "BPJS PBI FASKES LUAR (NONAKTIF)" {
		t.Errorf("guarantor %q, want the SIMPUS label with NONAKTIF", c.Guarantor)
	}

	opts := renderOptions{WidthDots: 384}
	patient := renderCard(c, sheetPatient, opts)
	for _, want := range []string{
		"DATA PASIEN",
		"NAMA",
		"SITI RAHAYU",
		"NO. RM",
		"000123",
		"JAMINAN",
		"BPJS PBI FASKES LUAR",
		"NONAKTIF",
		"NOMOR BARU - DAFTAR DI LOKET",
	} {
		if !hasText(patient.Texts, want) {
			t.Errorf("fallback card is missing %q", want)
		}
	}
	if hasText(patient.Texts, "Di depan Anda") {
		t.Error("the fallback footer must replace the normal waiting note")
	}

	staff := renderCard(c, sheetStaff, opts)
	if !hasText(staff.Texts, "NOMOR BARU - DAFTAR DI LOKET") {
		t.Error("staff sheet is missing the new-number note")
	}
	if h := patient.Image.Bounds().Dy(); h > 101*8 {
		t.Errorf("fallback card height %d, want <= 808 dots (101 mm)", h)
	} else if h+16 > 104*8 {
		t.Errorf("fallback card plus feed %d, want <= 832 dots (104 mm)", h+16)
	}
}

func TestFormatCardTime(t *testing.T) {
	now := time.Date(2026, 11, 18, 9, 30, 7, 0, time.Local)
	cases := []struct {
		in           string
		wantShort    string
		wantDetailed string
	}{
		{"2026-11-18 09:30:42", "09.30", "09.30.42"},
		{"2026-11-18 09:30", "09.30", "09.30.07"},
		{"09:30:42", "09.30", "09.30.42"},
		{"09:30", "09.30", "09.30.07"},
		{"09.30.42", "09.30", "09.30.42"},
		{"2026-11-18T09:30:42+07:00", "09.30", "09.30.42"},
		{"", "09.30", "09.30.07"},
		{"bukan jam", "09.30", "09.30.07"},
	}
	for _, tc := range cases {
		short, detailed := formatCardTime(tc.in, now)
		if short != tc.wantShort || detailed != tc.wantDetailed {
			t.Errorf("formatCardTime(%q) = %q/%q, want %q/%q",
				tc.in, short, detailed, tc.wantShort, tc.wantDetailed)
		}
	}

	if short, detailed := formatCardTime("09:30", time.Time{}); short != "09.30" || detailed != "09.30.00" {
		t.Errorf("no fallback clock: %q/%q, want 09.30/09.30.00", short, detailed)
	}
	if short, detailed := formatCardTime("", time.Time{}); short != "" || detailed != "" {
		t.Errorf("empty clock: %q/%q, want empty", short, detailed)
	}
}

func TestGuaranteeOf(t *testing.T) {
	active := true
	inactive := false
	cases := []struct {
		name string
		p    *Patient
		b    *BPJSStatus
		want string
	}{
		{"umum", &Patient{}, nil, "UMUM"},
		{"raw patient type", &Patient{JenisPasien: "BPJS NON PBI FASKES LUAR"}, nil, "BPJS NON PBI FASKES LUAR"},
		{"raw type wins over bpjs fallback", &Patient{JenisPasien: "BPJS PBI", IsBPJS: true}, &BPJSStatus{IsBPJS: true, JenisPeserta: "BPJS NON PBI"}, "BPJS PBI"},
		{"bpjs fallback", &Patient{}, &BPJSStatus{IsBPJS: true, JenisPeserta: "BPJS NON PBI"}, "BPJS NON PBI"},
		{"patient bpjs", &Patient{IsBPJS: true}, nil, "BPJS"},
		{"status bpjs", nil, &BPJSStatus{IsBPJS: true}, "BPJS"},
		{"inactive raw type", &Patient{JenisPasien: "BPJS PBI", IsBPJS: true}, &BPJSStatus{IsBPJS: true, Aktif: &inactive}, "BPJS PBI (NONAKTIF)"},
		{"inactive fallback", &Patient{IsBPJS: true}, &BPJSStatus{IsBPJS: true, Aktif: &inactive}, "BPJS (NONAKTIF)"},
		{"inactive umum is not marked", &Patient{JenisPasien: "UMUM"}, &BPJSStatus{Aktif: &inactive}, "UMUM"},
		{"active", &Patient{IsBPJS: true}, &BPJSStatus{IsBPJS: true, Aktif: &active}, "BPJS"},
	}
	for _, c := range cases {
		if got := guaranteeOf(c.p, c.b); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestPrintedGuarantee(t *testing.T) {
	inactive := false
	cases := []struct {
		name string
		p    *Patient
		b    *BPJSStatus
		want string
	}{
		{"empty SIMPUS type falls back to UMUM", &Patient{}, nil, "UMUM"},
		{"nil patient falls back to UMUM", nil, nil, "UMUM"},
		{"bpjs participant is not a fallback", &Patient{IsBPJS: true}, &BPJSStatus{IsBPJS: true, JenisPeserta: "PBI"}, "UMUM"},
		{"01 Umum", &Patient{JenisPasien: "Umum"}, nil, "UMUM"},
		{"02 BPJS PBI", &Patient{JenisPasien: "BPJS PBI"}, nil, "BPJS PBI"},
		{"03 BPJS NON PBI", &Patient{JenisPasien: "BPJS NON PBI"}, nil, "BPJS NON PBI"},
		{"07 Umum - Luar Wilayah", &Patient{JenisPasien: "Umum - Luar Wilayah"}, nil, "UMUM - LUAR WILAYAH"},
		{"09 BPJS PBI Faskes Luar", &Patient{JenisPasien: "BPJS PBI Faskes Luar"}, nil, "BPJS PBI FASKES LUAR"},
		{"10 BPJS NON PBI Faskes Luar", &Patient{JenisPasien: "BPJS NON PBI Faskes Luar"}, nil, "BPJS NON PBI FASKES LUAR"},
		{"inactive BPJS note is kept", &Patient{JenisPasien: "BPJS PBI", IsBPJS: true}, &BPJSStatus{IsBPJS: true, Aktif: &inactive}, "BPJS PBI (NONAKTIF)"},
		{"empty type with inactive BPJS", &Patient{IsBPJS: true}, &BPJSStatus{IsBPJS: true, Aktif: &inactive}, "BPJS (NONAKTIF)"},
		{"inactive non-BPJS is not marked", &Patient{JenisPasien: "Umum"}, &BPJSStatus{Aktif: &inactive}, "UMUM"},
	}
	for _, c := range cases {
		if got := printedGuarantee(c.p, c.b); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFormatRM(t *testing.T) {
	cases := map[string]string{
		"000123":       "000123",
		"0012345":      "0012345",
		"123":          "123",
		"":             "",
		"00-12-345":    "0012345",
		"RM 00/12 345": "0012345",
	}
	for in, want := range cases {
		if got := formatRM(in); got != want {
			t.Errorf("formatRM(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestAgeText(t *testing.T) {
	now := time.Date(2026, 11, 24, 8, 14, 0, 0, time.Local)
	if got := ageText("1948-05-12", "2026-11-24", now); got != "78 tahun" {
		t.Errorf("age %q, want 78 tahun", got)
	}
	if got := ageText("1948-11-25", "2026-11-24", now); got != "77 tahun" {
		t.Errorf("birthday not yet reached: %q, want 77 tahun", got)
	}
	if got := ageText("", "2026-11-24", now); got != "" {
		t.Errorf("empty dob -> %q, want empty", got)
	}
}

func TestRenderSheets(t *testing.T) {
	c := cardFromQueue(ticketResult(), &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}
	patient := renderCard(c, sheetPatient, opts)
	staff := renderCard(c, sheetStaff, opts)

	if patient.Image.Bounds() != staff.Image.Bounds() {
		t.Errorf("sheets differ in size: %v vs %v", patient.Image.Bounds(), staff.Image.Bounds())
	}
	if !hasText(patient.Texts, "UNTUK PASIEN") {
		t.Error("patient sheet marker missing")
	}
	if !hasText(staff.Texts, "UNTUK PETUGAS") {
		t.Error("staff sheet marker missing")
	}
	if !hasText(patient.Texts, "Di depan Anda: 3 antrian") {
		t.Error("patient footer missing")
	}
	if hasText(staff.Texts, "Di depan Anda") {
		t.Error("staff sheet must not carry the patient footer")
	}
	if !hasText(patient.Texts, "DATA PASIEN") {
		t.Error("detail card is missing the DATA PASIEN band")
	}
	if bytes.Equal(patient.Image.Pix, staff.Image.Pix) {
		t.Error("patient and staff sheets are identical")
	}
}

func TestRenderDetailShowsAddressAndGuarantee(t *testing.T) {
	res := ticketResult()
	res.Patient.Alamat = "Dusun Keji RT 02 RW 03, Desa Keji"
	res.Patient.JenisPasien = "Bpjs Non Pbi Faskes Luar"
	res.Patient.IsBPJS = true
	res.BPJS = &BPJSStatus{IsBPJS: true, JenisPeserta: "PBI"}
	c := cardFromQueue(res, &Config{Print: PrintConfig{
		Puskesmas:  "UPTD PUSKESMAS LEREP",
		ShowLokasi: true,
	}}, time.Now())
	opts := renderOptions{WidthDots: 384}

	detail := renderCard(c, sheetPatient, opts)
	for _, want := range []string{
		"UPTD PUSKESMAS LEREP",
		"Puskesmas Lerep",
		"ALAMAT",
		"Dusun Keji",
		"Desa Keji",
		"NO. RM",
		"000123",
		"JAMINAN",
		"BPJS NON PBI FASKES LUAR",
	} {
		if !hasText(detail.Texts, want) {
			t.Errorf("detail card is missing %q", want)
		}
	}

	c.Variant = variantCompact
	compact := renderCard(c, sheetPatient, opts)
	for _, forbidden := range []string{"ALAMAT", "JAMINAN", "Dusun Keji", "BPJS NON PBI"} {
		if hasText(compact.Texts, forbidden) {
			t.Errorf("compact card must not contain %q", forbidden)
		}
	}
}

// The address gets the left column; NO. RM shares the narrow right column with
// USIA. Ordinary addresses must stay on one line, and only a genuinely long
// one may wrap to a second line.
func TestFitWrappedKeepsAddressOnOneLine(t *testing.T) {
	leftW := 384 - detailRightWidth - twoColumnGap

	lines, size := fitWrapped("Jl. Raya Lerep No. 12", fontPlexBold, 23, 20, 0, leftW, 2)
	if len(lines) != 1 {
		t.Errorf("short address wrapped to %v, want one line", lines)
	}
	if size > 23 {
		t.Errorf("short address size %d, want at most 23", size)
	}

	lines, _ = fitWrapped("Dusun Keji RT 02 RW 03, Desa Keji", fontPlexBold, 23, 20, 0, leftW, 2)
	if len(lines) != 2 {
		t.Errorf("long address lines %v, want two", lines)
	}

	veryLong := "Dusun Keji RT 02 RW 03, Desa Keji, Kecamatan Ungaran Barat, Kabupaten Semarang"
	lines, _ = fitWrapped(veryLong, fontPlexBold, 23, 20, 0, leftW, 2)
	if len(lines) != 2 {
		t.Fatalf("very long address lines %d, want at most 2", len(lines))
	}
	if !strings.HasSuffix(lines[1], "..") {
		t.Errorf("second line %q, want it truncated", lines[1])
	}

	// At 80 mm the same address fits on one line.
	wide := 576 - detailRightWidth - twoColumnGap
	lines, _ = fitWrapped("Dusun Keji RT 02 RW 03, Desa Keji", fontPlexBold, 23, 20, 0, wide, 2)
	if len(lines) != 1 {
		t.Errorf("80 mm address lines %v, want one", lines)
	}
}

func TestRenderLocationHiddenByDefault(t *testing.T) {
	res := ticketResult()
	res.Lokasi = "Puskesmas Lerep"
	opts := renderOptions{WidthDots: 384}

	c := cardFromQueue(res, &Config{}, time.Now())
	card := renderCard(c, sheetPatient, opts)
	if hasText(card.Texts, "LOKASI") {
		t.Errorf("LOKASI must be hidden by default, texts: %q", card.Texts)
	}

	c = cardFromQueue(res, &Config{Print: PrintConfig{ShowLokasi: true}}, time.Now())
	card = renderCard(c, sheetPatient, opts)
	if !hasText(card.Texts, "LOKASI") || !hasText(card.Texts, "Puskesmas Lerep") {
		t.Errorf("show_lokasi must draw the row, texts: %q", card.Texts)
	}
}

// The header is deployment text, so its capitalisation is the operator's, not
// the renderer's. Only the empty fallback is uppercase.
func TestRenderHeaderKeepsConfiguredCase(t *testing.T) {
	c := cardFromQueue(ticketResult(), &Config{Print: PrintConfig{Puskesmas: "Puskesmas Lerep"}}, time.Now())
	card := renderCard(c, sheetPatient, renderOptions{WidthDots: 384})
	if !hasText(card.Texts, "Puskesmas Lerep") {
		t.Errorf("header must keep the configured case, texts: %q", card.Texts)
	}
	if hasText(card.Texts, "PUSKESMAS LEREP") {
		t.Error("header must not be forced to uppercase")
	}
}

// The detail card carries more fields than before but must stay within the
// paper budget: 900 dots is about 112 mm, still shorter than the old 930-dot
// card and far below the 2000-dot canvas.
func TestDetailCardHeightBudget(t *testing.T) {
	res := ticketResult()
	res.Patient.Alamat = "Dusun Keji RT 02 RW 03, Desa Keji"
	res.Patient.JenisPasien = "BPJS NON PBI FASKES LUAR"
	res.Patient.IsBPJS = true
	c := cardFromQueue(res, &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}

	detail := renderCard(c, sheetPatient, opts)
	if h := detail.Image.Bounds().Dy(); h > 900 {
		t.Errorf("detail height %d, want <= 900 dots", h)
	}

	c.Variant = variantCompact
	compact := renderCard(c, sheetPatient, opts)
	if h := compact.Image.Bounds().Dy(); h >= detail.Image.Bounds().Dy() {
		t.Errorf("compact height %d, want less than detail %d",
			h, detail.Image.Bounds().Dy())
	}
}

// The printed-card budget excludes the printer's fixed head-to-cutter gap
// (17 mm on this POS-80C; see README "Paper margins"). 101 mm (808 dots) is
// the optimal length to the last printed row, and 104 mm (832 dots) is the
// hard maximum including the 2 mm bottom feed.
func TestCardLengthBudget(t *testing.T) {
	const (
		feedDots    = 16
		optimalDots = 101 * 8
		maxDots     = 104 * 8
	)
	opts := renderOptions{WidthDots: 384}

	real := cardFromQueue(ticketResult(), &Config{}, time.Now())
	sample := sampleCard(&Config{}, time.Now())

	for name, c := range map[string]cardData{"detail": real, "sample": sample} {
		h := renderCard(c, sheetPatient, opts).Image.Bounds().Dy()
		if h > optimalDots {
			t.Errorf("%s: printed card %d dots, want <= %d (101 mm)", name, h, optimalDots)
		}
		if got := h + feedDots; got > maxDots {
			t.Errorf("%s: printed card plus feed %d dots, want <= %d (104 mm)", name, got, maxDots)
		}
	}
}

func TestRenderCompactOmitsPatientData(t *testing.T) {
	c := cardFromQueue(ticketResult(), &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}

	detail := renderCard(c, sheetPatient, opts)
	c.Variant = variantCompact
	compact := renderCard(c, sheetPatient, opts)

	if hasText(compact.Texts, "DATA PASIEN") {
		t.Error("compact card must not have the DATA PASIEN band")
	}
	if !hasText(detail.Texts, "DATA PASIEN") {
		t.Error("detail card is missing the DATA PASIEN band")
	}
	for _, forbidden := range []string{
		"NAMA", "ALAMAT", "TGL. LAHIR", "USIA", "NO. RM", "JAMINAN", "BPJS", "UMUM",
		"Lengkapi data di loket",
	} {
		if hasText(compact.Texts, forbidden) {
			t.Errorf("compact card must not contain %q", forbidden)
		}
	}
	if compact.Image.Bounds().Dy() >= detail.Image.Bounds().Dy() {
		t.Errorf("compact height %d, want less than detail %d",
			compact.Image.Bounds().Dy(), detail.Image.Bounds().Dy())
	}
	if !hasText(compact.Texts, "Di depan Anda: 3 antrian") {
		t.Error("compact patient footer missing")
	}
}

func TestRenderBlankIsCompact(t *testing.T) {
	res := ticketResult()
	res.Mode = "blank"
	res.Patient = nil
	res.BPJS = nil
	c := cardFromQueue(res, &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}
	card := renderCard(c, sheetPatient, opts)

	if c.Variant != variantCompact {
		t.Fatalf("blank variant %v, want compact", c.Variant)
	}
	if hasText(card.Texts, "DATA PASIEN") {
		t.Error("blank card must not have the DATA PASIEN band")
	}
	for _, forbidden := range []string{
		"NAMA", "ALAMAT", "TGL. LAHIR", "USIA", "NO. RM", "JAMINAN", "BPJS", "UMUM",
		"Lengkapi data di loket", "Siti Rahayu",
	} {
		if hasText(card.Texts, forbidden) {
			t.Errorf("blank compact card must not contain %q", forbidden)
		}
	}
	if !hasText(card.Texts, "NOMOR ANTRIAN") {
		t.Error("blank compact card should still look like a queue card")
	}

	// Even if a caller forces detail, a blank card stays queue-only.
	c.Variant = variantDetail
	forced := renderCard(c, sheetPatient, opts)
	if hasText(forced.Texts, "DATA PASIEN") {
		t.Error("forced detail must not add patient data to a blank card")
	}
}

func TestRenderSampleAndDryRunMarked(t *testing.T) {
	c := sampleCard(&Config{}, time.Now())
	c.DryRun = true
	card := renderCard(c, sheetPatient, renderOptions{WidthDots: 384})

	for _, want := range []string{
		"CONTOH - TES CETAK",
		"MODE UJI",
		"TIDAK TERSIMPAN DI SIMPUS",
	} {
		if !hasText(card.Texts, want) {
			t.Errorf("sample card is missing %q", want)
		}
	}
}

func TestEncodeCardJobHasTwoSheetsAndCuts(t *testing.T) {
	c := cardFromQueue(ticketResult(), &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}
	job := encodeCardJob(c, opts, cardJobOptions{FeedLines: 1})

	if !bytes.HasPrefix(job, escInit) {
		t.Error("job must start with ESC @")
	}
	header := []byte{0x1D, 0x76, 0x30, 0x00}
	if n := bytes.Count(job, header); n != 2 {
		t.Errorf("raster headers %d, want 2", n)
	}
	if n := bytes.Count(job, escCut); n != 2 {
		t.Errorf("cut sequences %d, want 2", n)
	}
	if n := bytes.Count(job, escFeed(1)); n != 2 {
		t.Errorf("feed sequences %d, want 2", n)
	}
	idx := bytes.Index(job, header)
	if idx < 0 || idx+8 > len(job) {
		t.Fatal("raster header not found")
	}
	hdr := job[idx : idx+8]
	stride := int(hdr[4]) | int(hdr[5])<<8
	height := int(hdr[6]) | int(hdr[7])<<8
	if stride != 48 {
		t.Errorf("raster stride %d, want 48 bytes (384 dots)", stride)
	}
	if height < 500 {
		t.Errorf("raster height %d, want a full card", height)
	}
}

func TestEncodeCardJobCutAndFeedOptions(t *testing.T) {
	c := cardFromQueue(ticketResult(), &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}

	t.Run("feed lines", func(t *testing.T) {
		job := encodeCardJob(c, opts, cardJobOptions{FeedLines: 3})
		if n := bytes.Count(job, escFeed(3)); n != 2 {
			t.Errorf("3-line feed sequences %d, want 2", n)
		}
		if bytes.Contains(job, escFeed(4)) {
			t.Error("job still contains the old 4-line feed")
		}
	})

	t.Run("cut at end", func(t *testing.T) {
		job := encodeCardJob(c, opts, cardJobOptions{FeedLines: 1, CutAtEnd: true})
		if n := bytes.Count(job, escCut); n != 1 {
			t.Errorf("cut sequences %d, want 1", n)
		}
		if n := bytes.Count(job, escFeed(1)); n != 1 {
			t.Errorf("feed sequences %d, want 1", n)
		}
	})

	t.Run("feed dots replace lines", func(t *testing.T) {
		job := encodeCardJob(c, opts, cardJobOptions{FeedLines: 1, FeedDots: 16})
		if n := bytes.Count(job, escFeedDots(16)); n != 2 {
			t.Errorf("16-dot feed sequences %d, want 2", n)
		}
		if n := bytes.Count(job, escFeed(1)); n != 0 {
			t.Errorf("legacy line feed sequences %d, want 0 when feed_dots is set", n)
		}
	})

	t.Run("backfeed", func(t *testing.T) {
		job := encodeCardJob(c, opts, cardJobOptions{FeedLines: 1, BackfeedDots: 32})
		if n := bytes.Count(job, escReverseFeed(32)); n != 2 {
			t.Errorf("backfeed sequences %d, want 2", n)
		}

		end := encodeCardJob(c, opts, cardJobOptions{FeedLines: 1, BackfeedDots: 32, CutAtEnd: true})
		if n := bytes.Count(end, escReverseFeed(32)); n != 1 {
			t.Errorf("backfeed at end %d, want 1 (before the first sheet only)", n)
		}
	})

	t.Run("clamped", func(t *testing.T) {
		job := encodeCardJob(c, opts, cardJobOptions{FeedLines: -1, BackfeedDots: 200})
		if n := bytes.Count(job, escFeed(1)); n != 2 {
			t.Errorf("default feed sequences %d, want 2", n)
		}
		if n := bytes.Count(job, escReverseFeed(200)); n != 2 {
			t.Errorf("200-dot backfeed sequences %d, want 2", n)
		}

		ceiling := encodeCardJob(c, opts, cardJobOptions{FeedLines: 1, BackfeedDots: 300})
		if n := bytes.Count(ceiling, escReverseFeed(255)); n != 2 {
			t.Errorf("clamped 255-dot backfeed sequences %d, want 2", n)
		}

		feedCeiling := encodeCardJob(c, opts, cardJobOptions{FeedDots: 300})
		if n := bytes.Count(feedCeiling, escFeedDots(255)); n != 2 {
			t.Errorf("clamped 255-dot feed sequences %d, want 2", n)
		}
	})
}

func TestWritePDF(t *testing.T) {
	c := cardFromQueue(ticketResult(), &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}
	patient := renderCard(c, sheetPatient, opts).Image
	staff := renderCard(c, sheetStaff, opts).Image

	path := filepath.Join(t.TempDir(), "kartu.pdf")
	if err := writePDF(path, []*image.Gray{patient, staff}, 384); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-1.4")) {
		t.Error("PDF header missing")
	}
	if !bytes.Contains(data, []byte("/Count 2")) {
		t.Error("PDF must contain two pages")
	}
	if !bytes.Contains(data, []byte("/Subtype /Image")) {
		t.Error("PDF must contain raster images")
	}
	if !bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")) {
		t.Error("PDF EOF missing")
	}
}

// Printing is best effort. A failed print must not clear the result, must not
// leave the kiosk busy, and must be logged rather than surfaced to the patient.
func TestPrintTicketFailureDoesNotBreakTheFlow(t *testing.T) {
	a := testApp()
	a.prn = &fakePrinter{err: errors.New("kertas habis")}
	a.now = time.Now()

	res := ticketResult()
	a.showTicket(res)

	if a.result != res {
		t.Error("a failed print must keep the result on screen")
	}
	if a.screen != screenTicket {
		t.Errorf("screen %d, want the ticket screen", a.screen)
	}
	if a.errMsg != "" {
		t.Errorf("patient must not see a printer error, got %q", a.errMsg)
	}
}

// With a working printer the two-sheet job is sent exactly once per number,
// and the queue screen still appears.
func TestPrintTicketHappensOnce(t *testing.T) {
	a := testApp()
	fake := &fakePrinter{}
	a.prn = fake
	a.now = time.Now()

	a.showTicket(ticketResult())

	if fake.calls != 1 {
		t.Fatalf("print called %d times, want 1", fake.calls)
	}
	if len(fake.jobs) != 1 || len(fake.jobs[0]) == 0 {
		t.Fatal("no card bytes were sent")
	}
	if !bytes.Contains(fake.jobs[0], []byte{0x1D, 0x76, 0x30, 0x00}) {
		t.Error("job does not contain an ESC/POS raster image")
	}
	if a.screen != screenTicket {
		t.Error("ticket screen must still be shown")
	}
}

// Printing off is the default: no printer configured means no attempt at all.
func TestPrintTicketWithoutPrinterIsNoop(t *testing.T) {
	a := testApp()
	if a.prn != nil {
		t.Fatal("test app must start without a printer")
	}

	a.showTicket(ticketResult()) // must not panic
	if a.screen != screenTicket {
		t.Error("ticket screen must be shown even without a printer")
	}
}

// Copies reach the printer as configured, and a nonsense value is clamped
// rather than sending zero sets.
func TestPrintConfigNormalises(t *testing.T) {
	cases := []struct {
		cfg        PrintConfig
		wantWidth  int
		wantCopies int
	}{
		{PrintConfig{}, 384, 1},
		{PrintConfig{WidthDots: 576, Copies: 2}, 576, 2},
		{PrintConfig{WidthDots: 5, Copies: 0}, 384, 1},
		{PrintConfig{WidthDots: 500, Copies: -3}, 496, 1},
	}
	for _, c := range cases {
		if got := c.cfg.printWidthDots(); got != c.wantWidth {
			t.Errorf("width %d -> %d, want %d", c.cfg.WidthDots, got, c.wantWidth)
		}
		if got := c.cfg.printCopies(); got != c.wantCopies {
			t.Errorf("copies %d -> %d, want %d", c.cfg.Copies, got, c.wantCopies)
		}
	}
}

func TestPrintJobConfigDefaultsAndClamps(t *testing.T) {
	cases := []struct {
		name         string
		print        PrintConfig
		wantFeed     int
		wantFeedDots int
		wantBack     int
		wantEnd      bool
	}{
		{"default", PrintConfig{}, 1, 0, 0, false},
		{"tuned", PrintConfig{FeedLines: 3, FeedDots: 16, BackfeedDots: 120, CutMode: "end"}, 3, 16, 120, true},
		{"clamped", PrintConfig{FeedLines: 99, FeedDots: 300, BackfeedDots: 99}, 8, 255, 99, false},
		{"byte ceiling", PrintConfig{BackfeedDots: 300}, 1, 0, 255, false},
		{"negative", PrintConfig{FeedLines: -2, FeedDots: -2, BackfeedDots: -2}, 1, 0, 0, false},
		{"case", PrintConfig{CutMode: " END "}, 1, 0, 0, true},
	}
	for _, c := range cases {
		if got := c.print.printFeedLines(); got != c.wantFeed {
			t.Errorf("%s: feed %d, want %d", c.name, got, c.wantFeed)
		}
		if got := c.print.printFeedDots(); got != c.wantFeedDots {
			t.Errorf("%s: feed dots %d, want %d", c.name, got, c.wantFeedDots)
		}
		if got := c.print.printBackfeedDots(); got != c.wantBack {
			t.Errorf("%s: backfeed %d, want %d", c.name, got, c.wantBack)
		}
		if got := c.print.printCutAtEnd(); got != c.wantEnd {
			t.Errorf("%s: cut end %t, want %t", c.name, got, c.wantEnd)
		}
	}
}

// A config written before the print object must keep working: the old name
// and copy count are inherited, and the width is rounded to whole bytes.
func TestLoadConfigPrintFallback(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	body := `{"mock":true,"printer":{"name":"  EPSON TM-T82  ","width":48,"copies":2},` +
		`"print":{"faskes":"  Puskesmas Lerep  ","width_dots":383,` +
		`"feed_lines":3,"feed_dots":16,"backfeed_dots":120,"cut_mode":" END "}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", path)

	cfg, _, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Print.PrinterName != "EPSON TM-T82" {
		t.Errorf("printer name %q, want the trimmed legacy name", cfg.Print.PrinterName)
	}
	if cfg.Print.Faskes != "Puskesmas Lerep" {
		t.Errorf("faskes %q, want it trimmed", cfg.Print.Faskes)
	}
	if cfg.Print.WidthDots != 376 {
		t.Errorf("width %d, want 376 (383 rounded down to a byte)", cfg.Print.WidthDots)
	}
	if cfg.Print.Copies != 2 {
		t.Errorf("copies %d, want the legacy 2", cfg.Print.Copies)
	}
	if cfg.Print.FeedLines != 3 || cfg.Print.FeedDots != 16 ||
		cfg.Print.BackfeedDots != 120 || cfg.Print.CutMode != "end" {
		t.Errorf("job options = %+v, want 3/16/120/end", cfg.Print)
	}
}

// printerFromConfig returns nil when no printer is named. The old printer
// object still works so an existing config does not stop printing.
func TestPrinterFromConfig(t *testing.T) {
	cases := []struct {
		name string
		cfg  *Config
		want bool
	}{
		{"off by default", &Config{}, false},
		{"print object", &Config{Print: PrintConfig{PrinterName: "EPSON TM-T82"}}, true},
		{"legacy object", &Config{Printer: PrinterConfig{Name: "EPSON TM-T82"}}, true},
		{"nil config", nil, false},
	}
	for _, c := range cases {
		got := printerFromConfig(c.cfg)
		if (got != nil) != c.want {
			t.Errorf("%s: printer=%v, want %v", c.name, got, c.want)
		}
	}

	// A name padded with spaces is invisible in a text editor but makes
	// OpenPrinter fail, so LoadConfig trims it before it gets here.
	cfg := &Config{Print: PrintConfig{PrinterName: "  EPSON TM-T82  "}}
	cfg.normalize()
	got := printerFromConfig(cfg)
	if got == nil {
		t.Fatal("padded name must still produce a printer")
	}
	if got.String() != "EPSON TM-T82" {
		t.Errorf("printer name %q, want it trimmed", got.String())
	}
}

// The sample card must be recognisable as a test, or it will be handed to a
// patient as a real number.
func TestSampleCardIsMarked(t *testing.T) {
	c := sampleCard(&Config{}, time.Now())
	card := renderCard(c, sheetPatient, renderOptions{WidthDots: 384})
	if !hasText(card.Texts, "CONTOH") {
		t.Error("sample card must say CONTOH")
	}
	if !hasText(card.Texts, "NOMOR ANTRIAN") {
		t.Error("sample card should look like a real one")
	}
}

// Staff need to see the outcome without opening a log file: printing is silent
// by design, so the staff menu is the only place a broken printer shows up.
func TestTestPrintReportsResult(t *testing.T) {
	a := testApp()
	a.now = time.Now()

	good := &fakePrinter{name: "EPSON TM-T82"}
	a.prn = good
	a.testPrint()
	if !strings.Contains(a.printNote, "EPSON TM-T82") {
		t.Errorf("success note %q should name the printer", a.printNote)
	}
	if good.calls != 1 {
		t.Errorf("print called %d times, want 1", good.calls)
	}

	bad := &fakePrinter{name: "EPSON TM-T82", err: errors.New("kertas habis")}
	a.prn = bad
	a.testPrint()
	if !strings.Contains(a.printNote, "kertas habis") {
		t.Errorf("failure note %q should carry the reason", a.printNote)
	}
}

// The staff menu must state whether printing is on, and offer a test only when
// there is a printer to test.
func TestStaffMenuShowsPrinterState(t *testing.T) {
	t.Run("off", func(t *testing.T) {
		a := testApp()
		tt := newTester(a)
		clickAll(t, tt, "Petugas")
		if !tt.HasText("Printer: mati") {
			t.Errorf("menu should say printing is off, texts: %q", tt.Texts())
		}
		if tt.HasText("Tes cetak") {
			t.Error("no test button without a printer")
		}
	})

	t.Run("configured", func(t *testing.T) {
		a := testApp()
		a.cfg.Print.Puskesmas = "Puskesmas Lerep"
		a.prn = &fakePrinter{name: "EPSON TM-T82"}
		tt := newTester(a)
		clickAll(t, tt, "Petugas")
		if !tt.HasText("EPSON TM-T82") {
			t.Errorf("menu should name the printer, texts: %q", tt.Texts())
		}
		if !tt.HasText("Header: Puskesmas Lerep") {
			t.Errorf("menu should show the loaded header, texts: %q", tt.Texts())
		}
		clickAll(t, tt, "Tes cetak")
		if !tt.HasText("Terkirim ke") {
			t.Errorf("menu should report the result, texts: %q", tt.Texts())
		}
	})

	t.Run("header missing", func(t *testing.T) {
		a := testApp()
		a.prn = &fakePrinter{name: "EPSON TM-T82"}
		tt := newTester(a)
		clickAll(t, tt, "Petugas")
		if !tt.HasText("Header: PUSKESMAS (isi print.puskesmas)") {
			t.Errorf("menu should warn about the empty header, texts: %q", tt.Texts())
		}
	})
}
