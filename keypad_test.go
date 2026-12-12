package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The on-screen keypad follows the phone layout: 1-2-3 on top, 0 between the
// two utility keys at the bottom. The fit check keeps the fourth row from
// pushing the Cari button off a 1024x768 screen.
func TestKeypadUsesStandardLayout(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1024, 768)
	clickAll(t, tt, "Punya Nomor RM / NIK / BPJS")

	// Access gives the button's box, not the box of the digit inside it.
	at := func(name string) ui.Rect {
		t.Helper()
		info, ok := tt.Access(name)
		if !ok {
			t.Fatalf("no accessible element %q", name)
		}
		return info.Bounds
	}

	for _, row := range [][3]string{{"1", "2", "3"}, {"4", "5", "6"}, {"7", "8", "9"}} {
		left, mid, right := at(row[0]), at(row[1]), at(row[2])
		if left.Y != mid.Y || mid.Y != right.Y {
			t.Errorf("row %v not level: y=%v %v %v", row, left.Y, mid.Y, right.Y)
		}
		if !(left.X < mid.X && mid.X < right.X) {
			t.Errorf("row %v not left to right: x=%v %v %v", row, left.X, mid.X, right.X)
		}
	}

	if at("1").Y >= at("4").Y || at("4").Y >= at("7").Y {
		t.Errorf("rows not top to bottom: 1=%v 4=%v 7=%v", at("1").Y, at("4").Y, at("7").Y)
	}

	clear, zero, back := at("Kosongkan semua"), at("0"), at("Hapus satu angka")
	if clear.Y != zero.Y || zero.Y != back.Y {
		t.Errorf("bottom row not level: y=%v %v %v", clear.Y, zero.Y, back.Y)
	}
	if !(clear.X < zero.X && zero.X < back.X) {
		t.Errorf("bottom row not left to right: x=%v %v %v", clear.X, zero.X, back.X)
	}
	if zero.Y <= at("8").Y {
		t.Errorf("0 is not below 8: 0=%v 8=%v", zero.Y, at("8").Y)
	}

	for _, name := range []string{"1", "0", "Kosongkan semua", "Hapus satu angka"} {
		r := at(name)
		if r.H < 56 {
			t.Errorf("%q is too short to tap: %v", name, r.H)
		}
	}

	cari := at("Cari")
	if back.Y+back.H > cari.Y {
		t.Errorf("keypad overlaps the action bar: keypad bottom %v, Cari top %v",
			back.Y+back.H, cari.Y)
	}
}
