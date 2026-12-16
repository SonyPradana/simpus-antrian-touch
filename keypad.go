package main

import "github.com/egoist/mygo/ui"

// keypad builds the on-screen number keyboard. Big digits, wide touch
// targets, no unnecessary buttons — elderly patients use one finger.
//
// The digits follow the phone keypad patients already know: 1-2-3 on the top
// row and 0 on the bottom row between the two utility keys. Finger memory
// beats a row of nine numbers.
//
// The delete button is written as a word, not an arrow glyph: the kiosk's
// system font does not always have a "⌫" glyph and renders an empty box.
func keypad(c *ui.Context, digits *string, onTouch func()) {
	keys := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}
	// The keypad is the tallest fixed block on this screen. The shared layout
	// tightens its gaps first; keys only get shorter on windows too short for
	// a 1024x768 display, and never below 56px.
	keyH, keyGap := float32(72), float32(8)
	digitFont, utilFont := float32(34), float32(18)
	if _, h := c.Size(); h < 650 {
		keyH, keyGap = 56, 5
		digitFont = 30
	} else if h < 700 {
		keyH, keyGap = 64, 8
		digitFont = 32
	}
	ui.Grid(c).Columns(3).Gap(keyGap).Children(func() {
		for _, k := range keys {
			key := k
			if ui.Button(c.Key("digit-"+key), key).FontSize(digitFont).Height(keyH).Clicked() {
				if appendDigit(digits, key) {
					onTouch()
				}
			}
		}
		if ui.Button(c.Key("keypad-clear"), "Kosong").Label("Kosongkan semua").
			FontSize(utilFont).Height(keyH).Clicked() {
			*digits = ""
			onTouch()
		}
		if ui.Button(c.Key("digit-0"), "0").FontSize(digitFont).Height(keyH).Clicked() {
			if appendDigit(digits, "0") {
				onTouch()
			}
		}
		if ui.Button(c.Key("keypad-back"), "Hapus").Label("Hapus satu angka").
			FontSize(utilFont).Height(keyH).Clicked() {
			d := CleanIdentifier(*digits)
			if d != "" {
				*digits = d[:len(d)-1]
			} else {
				*digits = ""
			}
			onTouch()
		}
	})
}

// appendDigit appends one digit at the end and reports whether the box
// changed. The box stops at 16 digits: NIK is the longest number, so further
// taps add nothing.
func appendDigit(digits *string, d string) bool {
	clean := CleanIdentifier(*digits)
	if len(clean) >= maxIdentLen {
		return false
	}
	*digits = clean + d
	return true
}
