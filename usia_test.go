package main

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// ageDetailText is the identity screen's age in calendar units at the
// kiosk's local date. The printed card's ageText stays year-only.
func TestAgeDetailText(t *testing.T) {
	at := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, 9, 30, 0, 0, time.Local)
	}
	cases := []struct {
		name string
		dob  string
		now  time.Time
		want string
	}{
		{"contoh", "1974-05-05", at(2026, time.December, 26), "52 tahun 7 bulan 21 hari"},
		{"lahir hari ini", "2026-12-26", at(2026, time.December, 26), "0 hari"},
		{"lahir hari ini malam", "2026-12-26", time.Date(2026, 12, 26, 23, 59, 59, 0, time.Local), "0 hari"},
		{"11 bulan 30 hari", "2025-01-31", at(2026, time.January, 30), "11 bulan 30 hari"},
		{"11 bulan 30 hari dari awal bulan", "2025-01-01", at(2025, time.December, 31), "11 bulan 30 hari"},
		{"tepat ulang tahun", "1974-12-26", at(2026, time.December, 26), "52 tahun"},
		{"sehari sebelum ulang tahun", "1974-12-26", at(2026, time.December, 25), "51 tahun 11 bulan 29 hari"},
		{"hanya hari", "2026-12-20", at(2026, time.December, 26), "6 hari"},
		{"hanya bulan", "2026-10-26", at(2026, time.December, 26), "2 bulan"},
		{"hanya tahun", "2020-12-26", at(2026, time.December, 26), "6 tahun"},
		{"29 feb kabisat", "2024-02-29", at(2028, time.February, 29), "4 tahun"},
		{"29 feb tahun biasa", "2024-02-29", at(2025, time.February, 28), "1 tahun"},
		{"29 feb sehari sebelum", "2024-02-29", at(2025, time.February, 27), "11 bulan 29 hari"},
		{"29 feb setelah", "2024-02-29", at(2025, time.March, 1), "1 tahun 1 hari"},
		{"29 feb ke tahun kabisat", "2024-02-29", at(2028, time.February, 28), "3 tahun 11 bulan 30 hari"},
		{"tanggal 31 ke 28 feb", "2025-01-31", at(2025, time.February, 28), "1 bulan"},
		{"tanggal 31 ke 1 maret", "2025-01-31", at(2025, time.March, 1), "1 bulan 1 hari"},
		{"tanggal 31 ke 30 maret", "2025-01-31", at(2025, time.March, 30), "1 bulan 30 hari"},
		{"tanggal 31 ke 31 maret", "2025-01-31", at(2025, time.March, 31), "2 bulan"},
		{"31 desember ke 31 januari", "2025-12-31", at(2026, time.January, 31), "1 bulan"},
		{"31 desember ke 30 januari", "2025-12-31", at(2026, time.January, 30), "30 hari"},
		{"format lain", "05-05-1974", at(2026, time.December, 26), "52 tahun 7 bulan 21 hari"},
		{"kosong", "", at(2026, time.December, 26), ""},
		{"bukan tanggal", "bukan-tanggal", at(2026, time.December, 26), ""},
		{"tanggal tidak ada", "2026-02-30", at(2026, time.December, 26), ""},
		{"masa depan", "2026-12-27", at(2026, time.December, 26), ""},
		{"besok tahun depan", "2027-01-01", at(2026, time.December, 31), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ageDetailText(c.dob, c.now); got != c.want {
				t.Errorf("ageDetailText(%q, %s)=%q, want %q",
					c.dob, c.now.Format("2006-01-02"), got, c.want)
			}
		})
	}
}

type ageParts struct {
	years, months, days int
}

func parseAgeUnits(s string) (ageParts, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 || len(fields)%2 != 0 {
		return ageParts{}, fmt.Errorf("format usia tidak dikenal: %q", s)
	}
	var p ageParts
	for i := 0; i < len(fields); i += 2 {
		n, err := strconv.Atoi(fields[i])
		if err != nil {
			return ageParts{}, fmt.Errorf("angka usia tidak valid di %q: %w", s, err)
		}
		switch fields[i+1] {
		case "tahun":
			p.years = n
		case "bulan":
			p.months = n
		case "hari":
			p.days = n
		default:
			return ageParts{}, fmt.Errorf("satuan usia tidak dikenal %q di %q", fields[i+1], s)
		}
	}
	return p, nil
}

func dateOnlyUTC(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// addAgeToBirth applies the age units back to the birth date using the same
// end-of-month clamping rule, so the test can check that the text matches a
// real calendar age.
func addAgeToBirth(birth time.Time, p ageParts) time.Time {
	y, m, d := birth.Date()
	total := int(m) - 1 + p.months
	ny := y + p.years + total/12
	nm := time.Month(total%12 + 1)
	last := dateOnlyUTC(ny, nm+1, 0).Day()
	if d > last {
		d = last
	}
	return dateOnlyUTC(ny, nm, d).AddDate(0, 0, p.days)
}

// Advancing the reference by one day must never make the age in days go
// backwards, including across month ends and leap days.
func TestAgeDetailDaysNeverDecrease(t *testing.T) {
	births := []string{
		"1974-05-05",
		"2000-02-29",
		"2024-02-29",
		"2025-01-31",
		"2025-12-31",
		"2026-12-26",
	}
	start := dateOnlyUTC(2027, time.January, 1)
	for _, dob := range births {
		birthTime, ok := parseCardDate(dob)
		if !ok {
			t.Fatalf("parseCardDate(%q) failed", dob)
		}
		by, bm, bd := birthTime.Date()
		birth := dateOnlyUTC(by, bm, bd)
		prevDays := -1
		for offset := 0; offset < 1100; offset++ {
			ref := start.AddDate(0, 0, offset)
			refLocal := time.Date(ref.Year(), ref.Month(), ref.Day(), 12, 0, 0, 0, time.Local)
			text := ageDetailText(dob, refLocal)
			if text == "" {
				t.Fatalf("lahir %s, acuan %s: usia kosong", dob, ref.Format("2006-01-02"))
			}
			parts, err := parseAgeUnits(text)
			if err != nil {
				t.Fatalf("lahir %s, acuan %s: %v", dob, ref.Format("2006-01-02"), err)
			}
			if parts.years < 0 || parts.months < 0 || parts.months > 11 || parts.days < 0 {
				t.Fatalf("lahir %s, acuan %s: unit usia tidak wajar %+v",
					dob, ref.Format("2006-01-02"), parts)
			}
			if got := addAgeToBirth(birth, parts); !got.Equal(ref) {
				t.Fatalf("lahir %s, acuan %s: %q diterapkan ke %s, bukan %s",
					dob, ref.Format("2006-01-02"), text,
					got.Format("2006-01-02"), ref.Format("2006-01-02"))
			}
			days := int(ref.Sub(birth) / (24 * time.Hour))
			if days <= prevDays {
				t.Fatalf("lahir %s, acuan %s: usia %d hari tidak naik dari %d (%q)",
					dob, ref.Format("2006-01-02"), days, prevDays, text)
			}
			prevDays = days
		}
	}
}

func confirmFixture(dob string) *app {
	a := layoutFixture(screenConfirm)
	a.lookupRes.Patient.TanggalLahir = dob
	return a
}

// The confirmation screen shows Tanggal lahir and Usia as separate rows, in
// that order, using the same value typography as the other identity rows.
func TestConfirmShowsUsiaBelowTanggalLahir(t *testing.T) {
	a := confirmFixture("1974-05-05")
	tt := ui.NewTester(a.view, 1024, 768)
	tt.Frame()

	wantBorn := formatCardDate("1974-05-05", tt.Now())
	wantAge := ageDetailText("1974-05-05", tt.Now())
	if wantAge == "" {
		t.Fatalf("ageDetailText returned empty for %s", tt.Now().Format("2006-01-02"))
	}

	bornLabel, ok := tt.Access("Tanggal lahir")
	if !ok {
		t.Fatalf("Tanggal lahir label missing, texts: %q", tt.Texts())
	}
	usiaLabel, ok := tt.Access("Usia")
	if !ok {
		t.Fatalf("Usia label missing, texts: %q", tt.Texts())
	}
	bornValue, ok := tt.Access(wantBorn)
	if !ok {
		t.Fatalf("birth date value %q missing, texts: %q", wantBorn, tt.Texts())
	}
	usiaValue, ok := tt.Access(wantAge)
	if !ok {
		t.Fatalf("age value %q missing, texts: %q", wantAge, tt.Texts())
	}

	if usiaLabel.Bounds.Y <= bornLabel.Bounds.Y {
		t.Errorf("Usia row (y=%.1f) is not below Tanggal lahir (y=%.1f)",
			usiaLabel.Bounds.Y, bornLabel.Bounds.Y)
	}
	if usiaValue.Bounds.Y <= bornValue.Bounds.Y {
		t.Errorf("Usia value (y=%.1f) is not below Tanggal lahir value (y=%.1f)",
			usiaValue.Bounds.Y, bornValue.Bounds.Y)
	}
	if abs(usiaLabel.Bounds.X-bornLabel.Bounds.X) > 1 {
		t.Errorf("Usia label x=%.1f is not in the same column as Tanggal lahir x=%.1f",
			usiaLabel.Bounds.X, bornLabel.Bounds.X)
	}
	// Label and value share one row.
	if abs(usiaValue.Bounds.Y-usiaLabel.Bounds.Y) > 8 {
		t.Errorf("Usia value y=%.1f is not on the label row y=%.1f",
			usiaValue.Bounds.Y, usiaLabel.Bounds.Y)
	}
	// Same value font as the other rows: the line height matches.
	if abs(usiaValue.Bounds.H-bornValue.Bounds.H) > layoutTolerance {
		t.Errorf("Usia value height %.1f differs from other value rows %.1f",
			usiaValue.Bounds.H, bornValue.Bounds.H)
	}
	// Tanggal lahir no longer carries the " · 52 tahun" suffix.
	if tt.HasText("·") {
		t.Errorf("Tanggal lahir still carries an age suffix, texts: %q", tt.Texts())
	}
	if strings.Contains(wantBorn, "tahun") {
		t.Errorf("unexpected birth date text %q", wantBorn)
	}
}

// Born today shows "0 hari" on the identity screen, computed from the kiosk
// clock rather than a fixed date.
func TestConfirmUsiaBornToday(t *testing.T) {
	a := layoutFixture(screenConfirm)
	tt := ui.NewTester(a.view, 1024, 768)
	today := tt.Now().Format("2006-01-02")
	a.lookupRes.Patient.TanggalLahir = today
	tt.Frame()

	if _, ok := tt.Find("0 hari"); !ok {
		t.Errorf("born today should show 0 hari, texts: %q", tt.Texts())
	}
	if _, ok := tt.Find("Usia"); !ok {
		t.Errorf("Usia row is missing for a newborn, texts: %q", tt.Texts())
	}
}

// An empty, invalid, or future birth date hides the Usia row (and an empty
// birth date hides the Tanggal lahir row as before).
func TestConfirmHidesUsiaWhenBirthDateUnusable(t *testing.T) {
	cases := []struct {
		name       string
		dob        string
		nilPatient bool
		wantBorn   bool
		wantRaw    string
	}{
		{"kosong", "", false, false, ""},
		{"tidak valid", "bukan-tanggal", false, true, "bukan-tanggal"},
		{"tanggal tidak ada", "2026-02-30", false, true, "2026-02-30"},
		{"masa depan", "2999-01-01", false, true, "01 Jan 2999"},
		{"pasien tidak ada", "", true, false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := confirmFixture(c.dob)
			if c.nilPatient {
				a.lookupRes.Patient = nil
			}
			tt := ui.NewTester(a.view, 1024, 768)
			tt.Frame()

			if _, ok := tt.Find("Usia"); ok {
				t.Errorf("Usia row must be hidden, texts: %q", tt.Texts())
			}
			_, hasBorn := tt.Find("Tanggal lahir")
			if hasBorn != c.wantBorn {
				t.Errorf("Tanggal lahir shown=%t, want %t, texts: %q",
					hasBorn, c.wantBorn, tt.Texts())
			}
			if c.wantRaw != "" {
				if _, ok := tt.Find(c.wantRaw); !ok {
					t.Errorf("birth date text %q missing, texts: %q", c.wantRaw, tt.Texts())
				}
			}
		})
	}
}
