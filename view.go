package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// screenLayout is the shared spacing scale. All screens take their page
// padding, gaps, and card padding from here, so a change in the theme's
// Spacing unit keeps the whole kiosk in step.
//
// The vertical scale tightens in steps as the window gets shorter. Buttons
// keep their minimum touch height; the space around them gives way first.
type screenLayout struct {
	pageX, pageY float32
	// pageTop is the top margin. It is smaller than pageY on short windows so
	// the fixed footer keeps its place while the content above gives room to
	// the Petugas gap.
	pageTop      float32
	sectionGap   float32
	frameGap     float32
	componentGap float32
	itemGap      float32
	cardPad      float32
	actionGap    float32
	contentMax   float32

	windowWidth  float32
	windowHeight float32
}

// Heights of the fixed pieces around the scrolling body. Kept here so the
// body's available height is computed from the same numbers the layout uses.
const (
	headerRowHeight float32 = 37 // title row at FontSize(28) bold
	dividerHeight   float32 = 1
	footerHeight    float32 = 44 // Petugas button height

	screenTitleHeight float32 = 40 // screen heading at FontSize(30) bold
	captionHeight     float32 = 24 // FontSize(18) line under a doctor button

	poliCardMinHeight     float32 = 120
	poliCardMaxHeight     float32 = 200
	doctorButtonMinHeight float32 = 72
	doctorButtonMaxHeight float32 = 200

	// The summary card is sized by its content, never stretched to fill the
	// screen. On short windows it tightens just enough to keep five rows above
	// the locked action bar without clipping the rows.
	summaryCardPad           float32 = 24
	summaryRowMinHeight      float32 = 60
	summaryRowMinHeightShort float32 = 56
	summaryRowGap            float32 = 16
	summaryRowGapShort       float32 = 8
	summaryLabelWidth        float32 = 200
	summaryLabelWidthShort   float32 = 140
	summaryRowGapX           float32 = 16

	// The Petugas button sits in the footer below the action bar. Keep at
	// least this much space between it and the buttons above, without moving
	// the Petugas button itself.
	minFooterGap float32 = 24
)

func layoutFor(c *ui.Context) screenLayout {
	t := c.Theme()
	windowW, windowH := c.Size()

	// Short screens get tighter vertical spacing first, so touch targets can
	// stay large. There is no horizontal change: the two-column grid still
	// needs room for the long cluster names.
	pageY := t.Space(3.5) // 28
	sectionGap := t.Space(2)
	frameGap := sectionGap
	componentGap := t.Space(1.75)
	itemGap := t.Space(1.25)
	cardPad := t.Space(2.5)
	actionGap := t.Space(1.5)
	switch {
	case windowH < 650:
		pageY = t.Space(1)
		sectionGap = t.Space(0.75)
		// The frame gaps around the header, scroll, action bar and footer
		// tighten further here: the top margin is too small to give the
		// whole Petugas clearance on its own.
		frameGap = t.Space(0.25)
		componentGap = t.Space(0.75)
		itemGap = t.Space(0.5)
		cardPad = t.Space(1)
		actionGap = t.Space(0.75)
	case windowH < 700:
		pageY = t.Space(2.25)
		sectionGap = t.Space(1.5)
		frameGap = sectionGap
		componentGap = t.Space(1.25)
		itemGap = t.Space(1)
		cardPad = t.Space(2)
		actionGap = t.Space(1.125)
	case windowH < 900:
		pageY = t.Space(3)
		sectionGap = t.Space(1.75)
		frameGap = sectionGap
		componentGap = t.Space(1.5)
		itemGap = t.Space(1.125)
		cardPad = t.Space(2.25)
		actionGap = t.Space(1.375)
	}

	// The footer clearance plus the smaller top margin keep every scrolling
	// viewport the same height as before the Petugas gap was added: the
	// margin gives back exactly the room the footer takes for the gap.
	pageTop := pageY + 4*sectionGap - minFooterGap - 3*frameGap
	if pageTop < 0 {
		pageTop = 0
	}

	return screenLayout{
		pageX:        t.Space(5), // 40
		pageY:        pageY,
		pageTop:      pageTop,
		sectionGap:   sectionGap,
		frameGap:     frameGap,
		componentGap: componentGap,
		itemGap:      itemGap,
		cardPad:      cardPad,
		actionGap:    actionGap,
		contentMax:   1120,
		windowWidth:  windowW,
		windowHeight: windowH,
	}
}

// footerClearance is the extra space above the footer so the query button is
// at least minFooterGap from an action button, even when the window is short
// and the frame gap is tight. It is padding inside the footer row, so the
// Petugas button itself stays on the same bottom line.
func (l screenLayout) footerClearance() float32 {
	if l.frameGap >= minFooterGap {
		return 0
	}
	return minFooterGap - l.frameGap
}

// contentHeight is the vertical room for the scrolling body between the
// header and the footer/action bar, after the fixed pieces and the gaps
// between them are taken out.
func (l screenLayout) contentHeight(hasAction bool) float32 {
	children := float32(4) // header, divider, scroll, footer
	if hasAction {
		children++
	}
	fixed := headerRowHeight + dividerHeight + footerHeight + l.footerClearance() +
		(children-1)*l.frameGap
	if hasAction {
		fixed += navButtonHeight
	}
	h := l.windowHeight - l.pageTop - l.pageY - fixed
	if h < 0 {
		return 0
	}
	return h
}

// blocksHeight is the room below a screen title after the title and the gap
// under it. Lists and cards take their row heights from this one number, so
// every screen follows the same rule instead of its own fixed sizes.
func (l screenLayout) blocksHeight(hasAction bool, gap float32) float32 {
	h := l.contentHeight(hasAction) - screenTitleHeight - gap
	if h < 0 {
		return 0
	}
	return h
}

// fitRows divides the room below a title between rows, allowing for a fixed
// extra per row (a caption) and the gaps between rows. The result is clamped
// so a row never becomes too small to tap or too tall to read comfortably.
func fitRows(room float32, rows int, extra, gap, minH, maxH float32) float32 {
	if rows < 1 {
		rows = 1
	}
	h := (room - float32(rows)*extra - float32(rows-1)*gap) / float32(rows)
	if h < minH {
		return minH
	}
	if h > maxH {
		return maxH
	}
	return h
}

func clampSize(v, min, max float32) float32 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

// poliCardHeight fills the two-column grid from the title down. Six polis
// make three rows on the target screens; the clamp keeps a card readable both
// on a very tall window and on a short one.
func (l screenLayout) poliCardHeight(count int) float32 {
	rows := (count + 1) / 2
	return fitRows(l.blocksHeight(true, l.componentGap), rows, 0, l.componentGap,
		poliCardMinHeight, poliCardMaxHeight)
}

// iconSize keeps the cluster icon proportional to the card: a marker, not a
// second control.
func (l screenLayout) iconSize(cardH float32) float32 {
	return cardH * 0.6
}

// cardFont makes the poli name grow with the card, but never below 22: the
// kiosk is read from standing distance. The upper clamp leaves room for the
// longest cluster name beside the icon in a two-column grid.
func (l screenLayout) cardFont(cardH float32) float32 {
	return clampSize(cardH*0.14, 22, 28)
}

// doctorButtonHeight applies the same fill-the-list rule to the doctor
// screen. Each row also needs its practice-hours caption, plus the gap
// between that caption and the button below it.
func (l screenLayout) doctorButtonHeight(count int) float32 {
	return fitRows(l.blocksHeight(true, l.componentGap), count, captionHeight+l.itemGap, l.itemGap,
		doctorButtonMinHeight, doctorButtonMaxHeight)
}

func (l screenLayout) doctorFont(buttonH float32) float32 {
	return clampSize(buttonH*0.16, 22, 30)
}

// summaryRowMinHeight is the fixed row height for the content-sized summary
// card. Short windows use the lower bound of the 56-64px range to keep all
// rows visible without scrolling.
func (l screenLayout) summaryRowMinHeight() float32 {
	if l.windowHeight > 0 && l.windowHeight < 650 {
		return summaryRowMinHeightShort
	}
	return summaryRowMinHeight
}

func (l screenLayout) summaryRowGap() float32 {
	if l.windowHeight > 0 && l.windowHeight < 650 {
		return summaryRowGapShort
	}
	return summaryRowGap
}

func (l screenLayout) summaryLabelWidth() float32 {
	if l.windowHeight > 0 && l.windowHeight < 650 {
		return summaryLabelWidthShort
	}
	return summaryLabelWidth
}

// actionWidths fits the bottom action bar into the window. The fixed widths
// stay on 1280x1024, 1024x768 and 819x614; on the narrow 150% window the
// secondary buttons give way first, while the primary action keeps its full
// width and every button keeps its 72px touch height.
func (l screenLayout) actionWidths(hasCancel, hasBack, hasPrimary bool) (cancel, back, primary float32) {
	cancel, back, primary = navCancelWidth, navBackWidth, navPrimaryWidth
	count := 0
	if hasCancel {
		count++
	}
	if hasBack {
		count++
	}
	if hasPrimary {
		count++
	}
	if count < 2 {
		return cancel, back, primary
	}
	avail := l.windowWidth - 2*l.pageX
	if avail > l.contentMax {
		avail = l.contentMax
	}
	// The caption row always contains a spacer before the primary action, so
	// the flex gap is paid once per button.
	room := avail - float32(count)*l.actionGap
	needed := float32(0)
	if hasCancel {
		needed += cancel
	}
	if hasBack {
		needed += back
	}
	if hasPrimary {
		needed += primary
	}
	if needed <= room {
		return cancel, back, primary
	}

	// Keep the primary action at its full width and shrink the secondary
	// buttons in proportion to their default widths.
	left := room
	if hasPrimary {
		if primary > left {
			primary = left
		}
		left -= primary
	}
	secondary := float32(0)
	if hasCancel {
		secondary += cancel
	}
	if hasBack {
		secondary += back
	}
	if secondary > 0 && left > 0 {
		scale := left / secondary
		if hasCancel {
			cancel *= scale
		}
		if hasBack {
			back *= scale
		}
	}
	return cancel, back, primary
}

// homeButtonFont keeps the long identity label readable beside the other
// choice on the narrow 150% window; the 160px touch target does not shrink.
func (l screenLayout) homeButtonFont() float32 {
	if l.windowWidth > 0 && l.windowWidth < 800 {
		return 20
	}
	return 24
}

const (
	navCancelWidth  float32 = 160
	navBackWidth    float32 = 220
	navPrimaryWidth float32 = 320
	navButtonHeight float32 = 72
)

// navAction is one button in the shared bottom action bar.
type navAction struct {
	label    string
	disabled bool
	fn       func()
}

// body picks the active screen. Each screen is small and has one primary
// action, so elderly patients do not have to choose among many buttons.
func (a *app) body(c *ui.Context) {
	switch a.screen {
	case screenHome:
		a.home(c)
	case screenIdentify:
		a.identify(c)
	case screenConfirm:
		a.confirm(c)
	case screenPoli:
		a.poliScreen(c)
	case screenDoctor:
		a.doctorScreen(c)
	case screenSummary:
		a.summary(c)
	case screenTicket:
		a.ticket(c)
	}
}

// hint shows a warning in the last 20 seconds before the screen returns to
// start. Before that it is empty, so the countdown does not distract.
func (a *app) hint() string {
	if a.screen == screenHome || a.screen == screenTicket || a.touchedAt.IsZero() || a.staffOpen {
		return ""
	}
	left := idleTimeout - a.now.Sub(a.touchedAt)
	if left > idleTimeout-idleWarn {
		return ""
	}
	if left < 0 {
		left = 0
	}
	// Rounded up: 19.2 seconds left shows "20 seconds", so the number is
	// never smaller than the time actually remaining.
	secs := int((left + time.Second - 1) / time.Second)
	return fmt.Sprintf("Layar kembali ke awal dalam %d detik", secs)
}

func (a *app) view(c *ui.Context) {
	c.SetTheme(a.theme)
	a.tick(c)
	t := c.Theme()
	l := layoutFor(c)
	act := a.actions()

	// Escape hatch for staff who plug in a keyboard: Ctrl+Alt+Q.
	c.OnWindowShortcut(ui.Ctrl|ui.Alt, ui.KeyQ, func() {
		a.log.Event("pintasan petugas: Ctrl+Alt+Q")
		a.staffOpen = true
	})

	ui.Column(c).Fill().Padding(l.pageTop, l.pageX, l.pageY, l.pageX).
		AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).WidthPercent(100).MaxWidth(l.contentMax).
			MinHeight(0).AlignSelf(ui.Center).Gap(l.frameGap).Children(func() {
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Antrian Pendaftaran").FontSize(28).Bold()
				ui.Spacer(c)
				ui.Text(c, a.hint()).FontSize(18).TextColor(t.TextMuted)
			})
			ui.Divider(c).Shrink(0)

			// The only scrolling region in the kiosk. The action bar and the
			// footer below sit outside it, so content can never cover them.
			ui.Scroll(c).Grow(1).MinHeight(0).KeepScrollbars(true).Children(func() {
				ui.Column(c).WidthPercent(100).MinHeight(l.contentHeight(!act.empty())).
					Gap(l.sectionGap).Children(func() {
					a.body(c)
				})
			})

			if a.errMsg != "" {
				ui.Row(c).Shrink(0).Gap(l.componentGap).Padding(l.cardPad).Radius(t.Radius).
					Background(t.Danger.Alpha(0.12)).Children(func() {
					ui.Text(c, a.errMsg).FontSize(20).TextColor(t.Danger).Grow(1)
					if ui.Button(c.Key("dismiss"), "Tutup").FontSize(18).Height(56).Clicked() {
						a.touch()
						a.errMsg = ""
					}
				})
			}
			if !act.empty() {
				a.actionBar(c, act.cancel, act.back, act.primary)
			}
			a.footer(c)
		})
	})
	a.staffDialog(c)
}

// staffDialog is the staff menu: switch display mode, then exit. A closed
// kiosk cannot be used until staff run it again, so one extra tap is cheap.
func (a *app) staffDialog(c *ui.Context) {
	ui.Modal(c, &a.staffOpen, func() {
		ui.Column(c).Gap(16).Width(560).Children(func() {
			ui.Text(c, "Menu Petugas").FontSize(26).Bold()

			// Mode switch on top, exit at the bottom: staff who open this dialog
			// far more often want to shrink the window than to close the
			// kiosk, and a destructive button should not be the one nearest the
			// thumb.
			a.windowModeRow(c)
			a.printerRow(c)
			ui.Divider(c)

			ui.Text(c, "Kiosk tidak bisa dipakai pasien sampai aplikasi dijalankan lagi.").
				FontSize(18).TextColor(c.Theme().TextMuted)
			ui.Row(c).Gap(16).Justify(ui.End).Children(func() {
				// Highlight "Batal": an accidental tap on the primary button
				// must mean staying on screen, not closing the kiosk.
				if ui.PrimaryButton(c.Key("staff-cancel"), "Batal").FontSize(20).Height(64).Clicked() {
					a.staffOpen = false
				}
				if ui.Button(c.Key("staff-quit"), "Keluar").FontSize(20).Height(64).
					TextColor(c.Theme().Danger).Clicked() {
					if a.quit != nil {
						a.quit()
					}
				}
			})
		})
	})
}

// windowModeRow provides a way out of full screen, and back in: one
// button whose label follows the current mode, so staff do not have to tell
// two buttons apart.
//
// The dialog deliberately stays open after a press. The label changes
// immediately, so staff see the press landed and can flip it back right away
// if it was the wrong one.
func (a *app) windowModeRow(c *ui.Context) {
	// With "windowed": true the window is already normal, so the button is
	// pointless. In tests a.setFullscreen is nil: there is no real window to
	// move, and a button with no effect is worse than none.
	if a.cfg.Windowed || a.setFullscreen == nil {
		return
	}
	label, action := "Layar penuh", "Pakai jendela biasa"
	if !a.fullscreen {
		label, action = "Jendela biasa", "Kembali ke layar penuh"
	}
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "Tampilan: "+label).FontSize(18).TextColor(c.Theme().TextMuted).Grow(1)
		if ui.Button(c.Key("staff-window-mode"), action).FontSize(18).Height(56).Clicked() {
			a.setFullscreenMode(!a.fullscreen)
		}
	})
}

// setFullscreenMode changes the display mode through one door, so app
// state and the MyGo window never disagree.
func (a *app) setFullscreenMode(fullscreen bool) {
	a.fullscreen = fullscreen
	if a.setFullscreen != nil {
		a.setFullscreen(fullscreen)
	}
	a.log.Event("tampilan: layar penuh=%t", fullscreen)
}

// printerRow shows which printer is configured and prints a sample card on
// demand. Printing is deliberately silent, so a printer that has been
// unplugged would otherwise go unnoticed until a patient complains.
func (a *app) printerRow(c *ui.Context) {
	if a.prn == nil {
		ui.Text(c, "Printer: mati, nomor hanya tampil di layar").
			FontSize(18).TextColor(c.Theme().TextMuted)
		return
	}
	ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
		header := "PUSKESMAS (isi print.puskesmas)"
		if name := a.cfg.printPuskesmas(); name != "" {
			header = name
		}
		ui.Text(c, "Printer: "+a.prn.String()+"  ·  Header: "+header).
			FontSize(18).TextColor(c.Theme().TextMuted).Grow(1)
		if ui.Button(c.Key("staff-print-test"), "Tes cetak").FontSize(18).Height(56).Clicked() {
			a.testPrint()
		}
	})
	if a.printNote != "" {
		ui.Text(c, a.printNote).FontSize(16).TextColor(c.Theme().TextMuted)
	}
}

func (a *app) home(c *ui.Context) {
	t := c.Theme()
	l := layoutFor(c)
	ui.Column(c).Grow(1).Center().Gap(l.sectionGap).Children(func() {
		ui.Text(c, "Selamat datang").FontSize(40).Bold()
		ui.Text(c, "Silakan pilih jenis kunjungan Anda").FontSize(22).TextColor(t.TextMuted)
		// The choice buttons share one row and shrink together on the narrow
		// 150% window; tighter horizontal padding keeps the long identity
		// label on one line while the 160px touch height stays intact.
		padX := float32(0)
		if l.windowWidth > 0 && l.windowWidth < 900 {
			padX = t.Space(2)
			if l.windowWidth < 800 {
				padX = t.Space(1.5)
			}
		}
		homeFont := l.homeButtonFont()
		ui.Row(c).WidthPercent(100).Gap(l.sectionGap).Justify(ui.Center).Children(func() {
			identify := ui.PrimaryButton(c.Key("identify"), "Punya Nomor RM / NIK / BPJS").
				FontSize(homeFont).Grow(1).MaxWidth(420).Height(160)
			if padX > 0 {
				identify = identify.PaddingX(padX)
			}
			if identify.Clicked() {
				a.touch()
				a.startIdentify()
			}
			blank := ui.Button(c.Key("blank"), "Pasien Baru").
				FontSize(homeFont).Grow(1).MaxWidth(420).Height(160)
			if padX > 0 {
				blank = blank.PaddingX(padX)
			}
			if blank.Clicked() {
				a.touch()
				a.startBlank()
			}
		})
	})
}

func (a *app) identify(c *ui.Context) {
	// One box for three number types: the patient does not have to pick a
	// type first, the digit count decides. The box is a TextInput, not a static
	// digit field, so a number can be pasted from the clipboard — and copied
	// again if staff need it.
	//
	// Its content is cleaned every frame. Stray letters and pasted numbers
	// with spaces are gone before they reach the server; the box catches up a
	// frame later.
	a.digits = CleanIdentifier(a.digits)
	hint, wrong := identHint(a.digits)
	t := c.Theme()
	l := layoutFor(c)

	ui.Column(c).Gap(l.componentGap).Children(func() {
		ui.Row(c).Gap(l.sectionGap).Children(func() {
			ui.Column(c).Grow(1).Gap(l.componentGap).Children(func() {
				ui.Text(c, "Masukkan identitas Anda").FontSize(30).Bold()
				// TextInput, not a static digit field: a number can be pasted
				// with Ctrl+V and copied again. The 16-digit limit is enforced
				// in CleanIdentifier, not MaxLength, so spaces in a pasted
				// number do not eat into the digit budget.
				ui.TextInput(c.Key("ident"), &a.digits).
					FontSize(34).Height(96).
					Placeholder("Nomor RM / NIK / Nomor BPJS").
					Label("Nomor RM, NIK, atau Nomor BPJS").
					AutoFocus().
					OnTextKey(func(k ui.TextKey) bool {
						if k.Key != ui.KeyEnter || k.Mods != 0 || a.busy {
							return false
						}
						// k.Text is the box content as Enter arrives; a.digits
						// can still be one frame behind it.
						a.digits = CleanIdentifier(k.Text())
						if !ParseIdentifier(a.digits).OK() {
							return false
						}
						a.touch()
						a.search()
						return true
					})

				color := t.TextMuted
				if wrong {
					color = t.Danger
				}
				ui.Text(c, hint).FontSize(18).TextColor(color)

				keypad(c, &a.digits, a.touch)
			})

			ui.Column(c).Width(320).Gap(l.componentGap).Children(func() {
				ui.Column(c).WidthPercent(100).Padding(l.cardPad).Radius(t.Radius).
					Background(t.Surface).Gap(l.itemGap).Children(func() {
					ui.Text(c, "Nomor RM ada di kartu berobat. NIK ada di KTP. Nomor BPJS ada di kartu BPJS.").
						FontSize(18).TextColor(t.TextMuted)
					ui.Text(c, "Spasi, titik, dan tanda hubung otomatis dibuang.").
						FontSize(16).TextColor(t.TextMuted)
					ui.Text(c, "Tekan Enter di keyboard atau tombol Cari.").
						FontSize(18).Bold()
				})
				ui.Spacer(c)
			})
		})
	})
}

// screenActions is the bottom action bar for the current screen. It is
// rendered once in view(), outside the scrolling content, so every screen
// keeps the bar at the same place and content can never cover it.
type screenActions struct {
	cancel  bool
	back    *navAction
	primary *navAction
}

func (s screenActions) empty() bool {
	return !s.cancel && s.back == nil && s.primary == nil
}

func (a *app) actions() screenActions {
	switch a.screen {
	case screenIdentify:
		parsed := ParseIdentifier(a.digits)
		return screenActions{
			cancel: true,
			primary: &navAction{
				label:    "Cari",
				disabled: a.busy || !parsed.OK(),
				fn:       a.search,
			},
		}
	case screenConfirm:
		res := a.lookupRes
		label := "Ya, Ini Saya"
		if res == nil || res.Patient == nil {
			label = "Lanjut"
		}
		return screenActions{
			cancel: true,
			back:   &navAction{label: "Bukan Saya", fn: a.goBack},
			primary: &navAction{label: label, fn: func() {
				a.blank = res == nil || res.Patient == nil
				a.screen = screenPoli
				a.loadPolis()
			}},
		}
	case screenPoli:
		return screenActions{cancel: true, back: &navAction{label: "Kembali", fn: a.goBack}}
	case screenDoctor:
		return screenActions{cancel: true, back: &navAction{label: "Ganti Poli", fn: a.goBack}}
	case screenSummary:
		return screenActions{
			cancel: true,
			back:   &navAction{label: "Kembali", fn: a.goBack},
			primary: &navAction{
				label:    "Ambil Nomor Antrian",
				disabled: a.busy,
				fn:       a.submit,
			},
		}
	case screenTicket:
		if a.result == nil {
			return screenActions{back: &navAction{label: "Kembali", fn: a.reset}}
		}
		// The finished button sits below the number in the ticket body; the
		// bottom action bar is empty here.
		return screenActions{}
	}
	return screenActions{}
}

// actionBar puts the navigation buttons in the same place on every screen:
// Batal farthest from the main action, then one back/secondary action, then
// the primary action on the right.
func (a *app) actionBar(c *ui.Context, cancel bool, back, primary *navAction) {
	t := c.Theme()
	l := layoutFor(c)
	cancelW, backW, primaryW := l.actionWidths(cancel, back != nil, primary != nil)
	padX := float32(0)
	if l.windowWidth > 0 && l.windowWidth < 800 {
		padX = t.Space(2)
	}
	ui.Row(c).Shrink(0).WidthPercent(100).Gap(l.actionGap).AlignItems(ui.Center).Children(func() {
		if cancel {
			b := ui.Button(c.Key("cancel"), "Batal").
				FontSize(20).Height(navButtonHeight).Width(cancelW).
				TextColor(t.TextMuted)
			if padX > 0 {
				b = b.PaddingX(padX)
			}
			if b.Clicked() {
				a.touch()
				a.cancel()
			}
		}
		if back != nil {
			b := ui.Button(c.Key("back"), back.label).
				FontSize(20).Height(navButtonHeight).Width(backW).
				Disabled(back.disabled)
			if padX > 0 {
				b = b.PaddingX(padX)
			}
			if b.Clicked() {
				a.touch()
				back.fn()
			}
		}
		ui.Spacer(c)
		if primary != nil {
			if ui.PrimaryButton(c.Key("primary"), primary.label).
				FontSize(24).Height(navButtonHeight).Width(primaryW).
				Disabled(primary.disabled).Clicked() {
				a.touch()
				primary.fn()
			}
		}
	})
}

func (a *app) confirm(c *ui.Context) {
	res := a.lookupRes
	t := c.Theme()
	l := layoutFor(c)
	ui.Column(c).Grow(1).Gap(l.componentGap).Children(func() {
		ui.Text(c, "Konfirmasi identitas").FontSize(30).Bold()
		if res == nil || res.Patient == nil {
			ui.Text(c, "Data Anda belum ada di puskesmas").FontSize(30).Bold()
			ui.Text(c, "Nomor antrian tetap bisa diambil. Pendaftaran data dilakukan di loket.").
				FontSize(22).TextColor(t.TextMuted)
		} else {
			ui.Text(c, "Apakah ini Anda?").FontSize(24).TextColor(t.TextMuted)
			a.patientCard(c, res)
		}

		ui.Spacer(c)
	})
}

// patientCard is the identity summary. Every field comes from the lookup
// response; the guarantee is the same value printed on the queue card, so the
// screen and the paper cannot disagree.
func (a *app) patientCard(c *ui.Context, res *LookupResult) {
	t := c.Theme()
	l := layoutFor(c)
	p := res.Patient

	ui.Column(c).WidthPercent(100).Padding(l.cardPad).Radius(t.Radius).
		Background(t.Surface).Gap(l.itemGap).Children(func() {
		ui.Text(c, p.Nama).FontSize(42).Bold()
		a.patientRow(c, "No. RM", p.NoRM, t.Text)
		if p.TanggalLahir != "" {
			born := p.TanggalLahir
			if _, ok := parseCardDate(p.TanggalLahir); ok {
				born = formatCardDate(p.TanggalLahir, a.now)
			}
			a.patientRow(c, "Tanggal lahir", born, t.Text)
			if age := ageDetailText(p.TanggalLahir, a.now); age != "" {
				a.patientRow(c, "Usia", age, t.Text)
			}
		}
		addr := p.Alamat
		if p.Desa != "" {
			if addr != "" {
				addr += ", "
			}
			addr += p.Desa
		}
		a.patientRow(c, "Alamat", addr, t.Text)

		ui.Divider(c)
		ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
			ui.Text(c, "Jaminan Kesehatan").FontSize(20).Width(200).TextColor(t.TextMuted)
			ui.Text(c, guaranteeOf(p, res.BPJS)).FontSize(32).Bold().
				TextColor(guaranteeColor(c, p, res.BPJS)).Grow(1)
		})
		ui.Text(c, "Sesuai data puskesmas.").FontSize(18).TextColor(t.TextMuted)
	})
}

func (a *app) patientRow(c *ui.Context, label, value string, color ui.Color) {
	if value == "" {
		return
	}
	ui.Row(c).Gap(16).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).FontSize(20).Width(200).TextColor(c.Theme().TextMuted)
		ui.Text(c, value).FontSize(28).TextColor(color).Grow(1)
	})
}

func (a *app) poliScreen(c *ui.Context) {
	l := layoutFor(c)
	cardH := l.poliCardHeight(len(a.polis))
	iconH := l.iconSize(cardH)
	cardFont := l.cardFont(cardH)
	ui.Column(c).Grow(1).Gap(l.componentGap).Children(func() {
		ui.Text(c, "Pilih Poliklinik").FontSize(30).Bold()
		if len(a.polis) == 0 {
			a.emptyOrBusy(c, "Belum ada poli yang buka hari ini.")
		} else {
			// Two columns, not three: server names such as "Klaster 3
			// Dewasa dan Lansia" are long, and a narrower button would
			// truncate them. The row height follows the window, so the grid
			// fills the room between the title and the locked action bar.
			ui.Grid(c).Columns(2).Gap(l.componentGap).Children(func() {
				for _, p := range a.polis {
					poli := p
					// The icon is a marker, not a control: the whole button
					// still chooses the same poli with the same data.
					ui.Button(c.Key("poli-"+poli.ID), "").
						Height(cardH).Label("Poli " + poli.Nama).
						OnClick(func() {
							a.touch()
							a.choosePoli(poli)
						}).
						Children(func() {
							ui.Icon(c, poliIcon(poli.Nama)).Size(iconH, iconH).Shrink(0)
							ui.Text(c, poli.Nama).FontSize(cardFont).MaxLines(2).MinWidth(0)
						})
				}
			})
		}
	})
}

func (a *app) doctorScreen(c *ui.Context) {
	name := ""
	if a.poli != nil {
		name = a.poli.Nama
	}
	t := c.Theme()
	l := layoutFor(c)
	buttonH := l.doctorButtonHeight(len(a.doctors))
	buttonFont := l.doctorFont(buttonH)
	ui.Column(c).Grow(1).Gap(l.componentGap).Children(func() {
		ui.Textf(c, "Pilih Dokter — %s", name).FontSize(30).Bold()
		if len(a.doctors) == 0 {
			a.emptyOrBusy(c, "Belum ada dokter yang praktik di poli ini hari ini.")
		} else {
			ui.Column(c).Gap(l.itemGap).Children(func() {
				for _, d := range a.doctors {
					doc := d
					// The schedule goes below the button, not inside it: text inside
					// a button makes the patient's click area inconsistent.
					ui.Button(c.Key("dokter-"+doc.KodeDokter), doc.NamaDokter).
						FontSize(buttonFont).Height(buttonH).OnClick(func() {
						a.touch()
						a.doctor = &doc
						a.screen = screenSummary
					})
					ui.Textf(c, "Praktik %s · sisa kuota %d", doc.JamPraktek, doc.Kapasitas).
						FontSize(18).TextColor(t.TextMuted)
				}
			})
		}
	})
}

func (a *app) summary(c *ui.Context) {
	t := c.Theme()
	l := layoutFor(c)
	// No Grow here: the title and card sit at the top of the viewport and the
	// remaining space below stays empty.
	ui.Column(c).WidthPercent(100).Gap(l.sectionGap).Children(func() {
		ui.Text(c, "Periksa kembali").FontSize(30).Bold()
		ui.Column(c).WidthPercent(100).Gap(l.summaryRowGap()).Padding(summaryCardPad).
			Radius(t.Radius).Background(t.Surface).Children(func() {
			if a.lookupRes != nil && a.lookupRes.Patient != nil {
				a.summaryRow(c, "Nama", a.lookupRes.Patient.Nama, false)
				a.summaryRow(c, "No. RM", a.lookupRes.Patient.NoRM, false)
			}
			if a.poli != nil {
				a.summaryRow(c, "Poli", a.poli.Nama, true)
			}
			if a.doctor != nil {
				a.summaryRow(c, "Dokter", a.doctor.NamaDokter, true)
			}
			if a.lookupRes != nil {
				a.summaryRowColor(c, "Jaminan",
					guaranteeOf(a.lookupRes.Patient, a.lookupRes.BPJS),
					guaranteeColor(c, a.lookupRes.Patient, a.lookupRes.BPJS), false)
			}
		})
	})
}

func (a *app) summaryRow(c *ui.Context, label, value string, emphasized bool) {
	a.summaryRowColor(c, label, value, c.Theme().Text, emphasized)
}

func (a *app) summaryRowColor(c *ui.Context, label, value string, color ui.Color, emphasized bool) {
	l := layoutFor(c)
	ui.Row(c).MinHeight(l.summaryRowMinHeight()).Gap(summaryRowGapX).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(20).Width(l.summaryLabelWidth()).
			TextColor(c.Theme().TextMuted)
		if emphasized {
			ui.Text(c, value).FontSize(32).Bold().TextColor(color).Grow(1)
		} else {
			ui.Text(c, value).FontSize(28).TextColor(color).Grow(1)
		}
	})
}

func (a *app) ticket(c *ui.Context) {
	res := a.result
	t := c.Theme()
	l := layoutFor(c)
	if res == nil {
		ui.Column(c).Grow(1).Gap(l.sectionGap).Children(func() {
			a.emptyOrBusy(c, "Nomor antrian tidak tersedia.")
		})
		return
	}
	ui.Column(c).Grow(1).Gap(l.sectionGap).Children(func() {
		ui.Column(c).Grow(1).Center().Gap(l.componentGap).Children(func() {
			ui.Text(c, "Nomor Antrian Anda").FontSize(30).Bold()
			ui.Text(c, res.Queue.Kode).FontSize(120).Bold().TextColor(t.Accent)
			ui.Textf(c, "%s · %s", res.Poli.Nama, res.Dokter.NamaDokter).FontSize(24)
			if res.SudahTerdaftar {
				ui.Text(c, "Anda sudah terdaftar hari ini. Nomor di atas tetap berlaku.").
					FontSize(20).TextColor(t.Warning)
			}
			if res.Queue.MenungguAhead > 0 {
				ui.Textf(c, "Menunggu di depan: %d orang", res.Queue.MenungguAhead).
					FontSize(22).TextColor(t.TextMuted)
			}
			if res.DryRun {
				// This number is only a server calculation: no row in the database and
				// it does not appear on the calling screen. Staff must know the
				// difference.
				ui.Text(c, "MODE UJI — nomor ini tidak tersimpan.").
					FontSize(22).Bold().TextColor(t.Danger)
			}
			if res.Mode == "blank" {
				// The server only issues a number; new patient data is registered
				// by staff at the counter.
				ui.Text(c, "Pendaftaran data dilakukan di loket.").
					FontSize(20).TextColor(t.TextMuted)
			}
			if ui.PrimaryButton(c.Key("ticket-done"), a.ticketResetLabel()).
				FontSize(24).Height(72).Width(360).Clicked() {
				a.touch()
				a.reset()
			}
		})
	})
}

// emptyOrBusy explains why a list is empty: still loading, or genuinely
// nothing to show. The shared action bar below it always provides a way out.
func (a *app) emptyOrBusy(c *ui.Context, empty string) {
	ui.Column(c).Grow(1).Center().Gap(16).Children(func() {
		if a.busy {
			ui.Spinner(c)
			ui.Text(c, "Memuat…").FontSize(22).TextColor(c.Theme().TextMuted)
			return
		}
		ui.Text(c, empty).FontSize(22).TextColor(c.Theme().TextMuted)
	})
}

// footer holds the Petugas button. The exit used to be only a five-tap
// gesture on an invisible box in the corner: patients never found it, and staff
// missed it too because the target was small. A small button labeled "Petugas"
// is more honest — the kiosk must always have a visible way out.
func (a *app) footer(c *ui.Context) {
	l := layoutFor(c)
	ui.Row(c).Shrink(0).AlignItems(ui.Center).
		Padding(l.footerClearance(), 0, 0, 0).Children(func() {
		if a.busy {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c)
				ui.Text(c, "Mohon tunggu…").FontSize(16).TextColor(c.Theme().TextMuted)
			})
		}
		ui.Spacer(c)
		if ui.Button(c.Key("staff-open"), "Petugas").FontSize(16).Height(44).
			TextColor(c.Theme().TextMuted).Clicked() {
			a.log.Event("tombol petugas ditekan")
			a.staffOpen = true
		}
	})
}

// guaranteeColor uses color as a second cue only: the guarantee text itself
// says (NONAKTIF) when a BPJS card is inactive, so color is never the only
// signal.
func guaranteeColor(c *ui.Context, p *Patient, b *BPJSStatus) ui.Color {
	if bpjsInactive(p, b) {
		return c.Theme().Warning
	}
	if (p != nil && p.IsBPJS) || (b != nil && b.IsBPJS) {
		return c.Theme().Text
	}
	return c.Theme().TextMuted
}
