package main

import (
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// The design is fixed at 203 dpi: one design pixel is one printer dot. The
// fonts are embedded so a release zip needs nothing beside the exe.
//
//go:embed assets/fonts/ArchivoBlack-Regular.ttf
var archivoBlackTTF []byte

//go:embed assets/fonts/IBMPlexSans-Regular.ttf
var ibmPlexRegularTTF []byte

//go:embed assets/fonts/IBMPlexSans-Bold.ttf
var ibmPlexBoldTTF []byte

type fontKind int

const (
	fontArchivo fontKind = iota
	fontPlex
	fontPlexBold
)

var (
	archivoBlack = parseFont(archivoBlackTTF, "Archivo Black")
	plexRegular  = parseFont(ibmPlexRegularTTF, "IBM Plex Sans")
	plexBold     = parseFont(ibmPlexBoldTTF, "IBM Plex Sans Bold")

	faceMu    sync.Mutex
	faceCache = map[faceKey]font.Face{}
)

type faceKey struct {
	kind fontKind
	size int
}

func parseFont(data []byte, name string) *opentype.Font {
	f, err := opentype.Parse(data)
	if err != nil {
		panic("font " + name + ": " + err.Error())
	}
	return f
}

func faceOf(kind fontKind, size int) font.Face {
	if size < 1 {
		size = 1
	}
	key := faceKey{kind: kind, size: size}
	faceMu.Lock()
	defer faceMu.Unlock()
	if f, ok := faceCache[key]; ok {
		return f
	}
	var src *opentype.Font
	switch kind {
	case fontArchivo:
		src = archivoBlack
	case fontPlexBold:
		src = plexBold
	default:
		src = plexRegular
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    float64(size),
		DPI:     72, // 1 point = 1 dot at the design resolution.
		Hinting: font.HintingNone,
	})
	if err != nil {
		panic(fmt.Sprintf("face %v %d: %v", kind, size, err))
	}
	faceCache[key] = f
	return f
}

func ascent(kind fontKind, size int) int {
	return faceOf(kind, size).Metrics().Ascent.Ceil()
}

func descent(kind fontKind, size int) int {
	return faceOf(kind, size).Metrics().Descent.Ceil()
}

func lineHeight(kind fontKind, size int) int {
	m := faceOf(kind, size).Metrics()
	return (m.Ascent + m.Descent).Ceil()
}

func measureText(s string, kind fontKind, size, spacing int) int {
	if s == "" {
		return 0
	}
	f := faceOf(kind, size)
	if spacing == 0 {
		return font.MeasureString(f, s).Ceil()
	}
	var width fixed.Int26_6
	n := 0
	for _, r := range s {
		adv, _ := f.GlyphAdvance(r)
		width += adv + fixed.I(spacing)
		n++
	}
	if n > 0 {
		width -= fixed.I(spacing)
	}
	return width.Ceil()
}

// fitText shrinks text to minSize and then truncates with ".." so a value can
// never run off the paper.
func fitText(s string, kind fontKind, size, minSize, spacing, maxWidth int) (string, int) {
	s = strings.TrimSpace(s)
	if s == "" || maxWidth <= 0 {
		return "", size
	}
	if size < minSize {
		size = minSize
	}
	for size > minSize && measureText(s, kind, size, spacing) > maxWidth {
		size--
	}
	if measureText(s, kind, size, spacing) <= maxWidth {
		return s, size
	}
	runes := []rune(s)
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		cand := strings.TrimRight(string(runes), " ") + ".."
		if measureText(cand, kind, size, spacing) <= maxWidth {
			return cand, size
		}
	}
	return "", size
}

func wrapText(s string, kind fontKind, size, spacing, maxWidth int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := ""
	for _, word := range words {
		cand := word
		if cur != "" {
			cand = cur + " " + word
		}
		if measureText(cand, kind, size, spacing) <= maxWidth {
			cur = cand
			continue
		}
		if cur != "" {
			lines = append(lines, cur)
		}
		cur = word
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// fitWrapped keeps a value on one line by shrinking down to minSize. Only when
// it still does not fit at minSize does it wrap, and then no further than
// maxLines. That keeps ordinary addresses on one line and reserves the second
// line for genuinely long ones.
func fitWrapped(s string, kind fontKind, size, minSize, spacing, maxWidth, maxLines int) ([]string, int) {
	s = strings.TrimSpace(s)
	if s == "" || maxWidth <= 0 {
		return nil, size
	}
	if size < minSize {
		size = minSize
	}
	if maxLines < 1 {
		maxLines = 1
	}
	for sz := size; sz >= minSize; sz-- {
		if measureText(s, kind, sz, spacing) <= maxWidth {
			return []string{s}, sz
		}
	}
	lines := wrapText(s, kind, minSize, spacing, maxWidth)
	truncated := len(lines) > maxLines
	if truncated {
		lines = lines[:maxLines]
	}
	for i := range lines {
		lines[i], _ = fitText(lines[i], kind, minSize, minSize, spacing, maxWidth)
	}
	if truncated {
		// Say that the rest was dropped, rather than ending mid-address with
		// no sign that something is missing.
		last := len(lines) - 1
		lines[last], _ = fitText(lines[last]+"..", kind, minSize, minSize, spacing, maxWidth)
	}
	return lines, minSize
}

var (
	black = color.Gray{Y: 0}
	white = color.Gray{Y: 255}
)

const (
	cardMargin      = 28
	cardMaxHeight   = 2000
	labelColumn     = 100
	twoColumnGap    = 16
	markerHeight    = 52
	numberBoxHeight = 124
	dataBandHeight  = 40

	// The detail card is denser: it carries more data and must not become a
	// second sheet of paper. The compact card keeps its original spacing.
	detailMarkerHeight    = 40
	detailNumberBoxHeight = 116
	detailDataBandHeight  = 30

	// detailRightWidth is the NO. RM / USIA column. It is narrower than half
	// the paper so a normal address stays on one line; both rows use the same
	// width so NO. RM sits exactly above USIA.
	detailRightWidth = 128
)

// renderedCard is a 1-bit bitmap plus the text that was drawn, in order. The
// text list lets tests assert the content without OCR; the bitmap is what the
// printer receives.
type renderedCard struct {
	Image *image.Gray
	Texts []string
}

type renderOptions struct {
	WidthDots int
}

type cardVariant int

const (
	variantDetail cardVariant = iota
	variantCompact
)

func (v cardVariant) String() string {
	if v == variantCompact {
		return "compact"
	}
	return "detail"
}

type renderer struct {
	img      *image.Gray
	width    int
	height   int
	x0       int
	contentW int
	texts    []string
}

func newRenderer(widthDots int) *renderer {
	if widthDots < 128 {
		widthDots = 384
	}
	w := widthDots + 2*cardMargin
	img := image.NewGray(image.Rect(0, 0, w, cardMaxHeight))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	return &renderer{
		img:      img,
		width:    w,
		height:   cardMaxHeight,
		x0:       cardMargin,
		contentW: widthDots,
	}
}

func (r *renderer) crop(height int) *image.Gray {
	if height > r.height {
		height = r.height
	}
	return r.img.SubImage(image.Rect(0, 0, r.width, height)).(*image.Gray)
}

func (r *renderer) fill(x, y, w, h int, c color.Gray) {
	if w <= 0 || h <= 0 {
		return
	}
	rect := image.Rect(x, y, x+w, y+h).Intersect(r.img.Bounds())
	if rect.Empty() {
		return
	}
	draw.Draw(r.img, rect, &image.Uniform{C: c}, image.Point{}, draw.Src)
}

func (r *renderer) set(x, y int) {
	if image.Pt(x, y).In(r.img.Bounds()) {
		r.img.SetGray(x, y, black)
	}
}

func (r *renderer) strokeRect(x, y, w, h, t int) {
	r.fill(x, y, w, t, black)
	r.fill(x, y+h-t, w, t, black)
	r.fill(x, y, t, h, black)
	r.fill(x+w-t, y, t, h, black)
}

func (r *renderer) text(x, baseline int, s string, kind fontKind, size, spacing int, whiteText bool) {
	if s == "" {
		return
	}
	f := faceOf(kind, size)
	col := black
	if whiteText {
		col = white
	}
	d := font.Drawer{Dst: r.img, Src: image.NewUniform(col), Face: f}
	if spacing == 0 {
		d.Dot = fixed.P(x, baseline)
		d.DrawString(s)
	} else {
		pen := fixed.P(x, baseline)
		for _, ru := range s {
			d.Dot = pen
			d.DrawString(string(ru))
			adv, _ := f.GlyphAdvance(ru)
			pen.X += adv + fixed.I(spacing)
		}
	}
	r.texts = append(r.texts, s)
}

func (r *renderer) textCentered(baseline int, s string, kind fontKind, size, spacing int, whiteText bool) {
	w := measureText(s, kind, size, spacing)
	r.text(r.x0+(r.contentW-w)/2, baseline, s, kind, size, spacing, whiteText)
}

func (r *renderer) dotted(x, y, w, thickness int) {
	const on, period = 3, 7
	for i := 0; i < w; i += period {
		seg := on
		if i+seg > w {
			seg = w - i
		}
		r.fill(x+i, y, seg, thickness, black)
	}
}

func (r *renderer) cutLine(y int) {
	// A thin dashed guide, not the old scissors icon: the icon needed about
	// 30 dots of height and pushed the bottom margin down for no information
	// the staff did not already have.
	r.dotted(r.x0, y, r.contentW, 2)
}

// layout walks down the card, one block at a time. The cursor is the top of
// the next block; every helper advances it.
type layout struct {
	r *renderer
	y int
	// detail switches on the denser spacing and smaller blocks used by the
	// patient-data card. Compact cards keep the original measurements.
	detail bool
}

// gap is the blank after an info row and the height of its dotted rule.
// Compact keeps 8 + 2; detail uses 6 + 1 so the extra address row does not
// make the card taller than the old one.
func (l *layout) rowGap() int {
	if l.detail {
		return 5
	}
	return 8
}

func (l *layout) dottedHeight() int {
	if l.detail {
		return 1
	}
	return 2
}

func (l *layout) markerHeight() int {
	if l.detail {
		return detailMarkerHeight
	}
	return markerHeight
}

func (l *layout) numberBoxHeight() int {
	if l.detail {
		return detailNumberBoxHeight
	}
	return numberBoxHeight
}

func (l *layout) gap(n int) { l.y += n }

func (l *layout) marker(text string) {
	r := l.r
	h := l.markerHeight()
	r.strokeRect(r.x0, l.y, r.contentW, h, 3)
	size, spacing := 24, 8
	for size > 20 && measureText(text, fontPlexBold, size, spacing) > r.contentW-2*16 {
		if spacing > 2 {
			spacing -= 2
		} else {
			size--
		}
	}
	s, size := fitText(text, fontPlexBold, size, 20, spacing, r.contentW-2*16)
	baseline := l.y + (h+ascent(fontPlexBold, size)-descent(fontPlexBold, size))/2
	r.textCentered(baseline, s, fontPlexBold, size, spacing, false)
	l.y += h
}

func (l *layout) faskes(text string) {
	r := l.r
	s := strings.TrimSpace(text)
	if s == "" {
		s = "PUSKESMAS"
	}
	s, size := fitText(s, fontPlexBold, 20, 20, 2, r.contentW)
	baseline := l.y + ascent(fontPlexBold, size)
	r.textCentered(baseline, s, fontPlexBold, size, 2, false)
	w := measureText(s, fontPlexBold, size, 2)
	r.fill(r.x0+(r.contentW-w)/2, baseline+6, w, 3, black)
	l.y = baseline + 6 + 3
}

func (l *layout) centeredLabel(text string) {
	r := l.r
	size := 20
	baseline := l.y + ascent(fontPlex, size)
	r.textCentered(baseline, text, fontPlex, size, 4, false)
	l.y = baseline + descent(fontPlex, size)
}

func (l *layout) numberBox(code string) {
	r := l.r
	h := l.numberBoxHeight()
	r.strokeRect(r.x0, l.y, r.contentW, h, 4)
	maxW := r.contentW - 2*12 - 2*4
	s, size := fitText(code, fontArchivo, 112, 48, 0, maxW)
	baseline := l.y + (h+ascent(fontArchivo, size)-descent(fontArchivo, size))/2
	r.textCentered(baseline, s, fontArchivo, size, 0, false)
	l.y += h
}

func (l *layout) infoRow(label, value string, valueSize int) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	r := l.r
	top := l.y
	labelSize := 20
	s, size := fitText(value, fontPlexBold, valueSize, 20, 0, r.contentW-labelColumn)
	baseline := top + max(ascent(fontPlex, labelSize), ascent(fontPlexBold, size))
	r.text(r.x0, baseline, strings.ToUpper(label), fontPlex, labelSize, 1, false)
	r.text(r.x0+labelColumn, baseline, s, fontPlexBold, size, 0, false)
	h := max(lineHeight(fontPlex, labelSize), lineHeight(fontPlexBold, size))
	l.y = top + h + l.rowGap()
	r.dotted(r.x0, l.y, r.contentW, l.dottedHeight())
	l.y += l.dottedHeight()
}

// infoRowWrap is infoRow for a value that must stay readable in full. The
// guarantee row can be longer than one line ("BPJS NON PBI FASKES LUAR
// (NONAKTIF)"), and truncating it would hide the non-active marker. It wraps
// into a second line instead, aligned under the first value.
func (l *layout) infoRowWrap(label, value string, valueSize int) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	r := l.r
	top := l.y
	labelSize := 20
	avail := r.contentW - labelColumn

	lines, size := fitWrapped(value, fontPlexBold, valueSize, 20, 0, avail, 2)
	if len(lines) == 0 {
		return
	}

	baseline := top + max(ascent(fontPlex, labelSize), ascent(fontPlexBold, size))
	r.text(r.x0, baseline, strings.ToUpper(label), fontPlex, labelSize, 1, false)
	for i, line := range lines {
		r.text(r.x0+labelColumn, baseline+i*lineHeight(fontPlexBold, size), line, fontPlexBold, size, 0, false)
	}
	h := max(lineHeight(fontPlex, labelSize), lineHeight(fontPlexBold, size)*len(lines))
	l.y = top + h + l.rowGap()
	r.dotted(r.x0, l.y, r.contentW, l.dottedHeight())
	l.y += l.dottedHeight()
}

func (l *layout) twoColRow(l1, v1, l2, v2 string) {
	rightW := (l.r.contentW - twoColumnGap) / 2
	l.twoColRowWidths(l1, v1, l2, v2, rightW)
}

// twoColRowWidths is twoColRow with an explicit right column width. The
// detail card uses a narrow right column so NO. RM and USIA line up, leaving
// the address most of the paper.
func (l *layout) twoColRowWidths(l1, v1, l2, v2 string, rightW int) {
	r := l.r
	top := l.y
	if rightW < 80 {
		rightW = 80
	}
	if rightW > r.contentW-twoColumnGap-80 {
		rightW = r.contentW - twoColumnGap - 80
	}
	colW := r.contentW - rightW - twoColumnGap
	rightX := r.x0 + r.contentW - rightW
	labelSize := 20
	labelBaseline := top + ascent(fontPlex, labelSize)
	r.text(r.x0, labelBaseline, l1, fontPlex, labelSize, 1, false)
	r.text(rightX, labelBaseline, l2, fontPlex, labelSize, 1, false)

	vTop := top + lineHeight(fontPlex, labelSize) + 4
	s1, size1 := fitText(v1, fontPlexBold, 26, 20, 0, colW)
	s2, size2 := fitText(v2, fontPlexBold, 26, 20, 0, rightW)
	if s1 != "" {
		r.text(r.x0, vTop+ascent(fontPlexBold, size1), s1, fontPlexBold, size1, 0, false)
	}
	if s2 != "" {
		r.text(rightX, vTop+ascent(fontPlexBold, size2), s2, fontPlexBold, size2, 0, false)
	}
	h := lineHeight(fontPlex, labelSize) + 4 +
		max(lineHeight(fontPlexBold, size1), lineHeight(fontPlexBold, size2))
	l.y = top + h + l.rowGap()
	r.dotted(r.x0, l.y, r.contentW, l.dottedHeight())
	l.y += l.dottedHeight()
}

// stackedPair draws two label-above-value fields side by side: ALAMAT on the
// left, NO. RM in the narrow right column that USIA uses. The address stays on
// one line whenever it fits by shrinking, and only wraps for long addresses.
func (l *layout) stackedPair(label, value, rightLabel, rightValue string) {
	value = strings.TrimSpace(value)
	rightValue = strings.TrimSpace(rightValue)
	switch {
	case value == "" && rightValue == "":
		return
	case rightValue == "":
		l.stackedField(label, value, 23)
		return
	case value == "":
		l.infoRow(rightLabel, rightValue, 24)
		return
	}

	r := l.r
	top := l.y
	labelSize := 20
	rightW := min(detailRightWidth, r.contentW)
	leftW := r.contentW - rightW - twoColumnGap
	rightX := r.x0 + r.contentW - rightW
	labelBaseline := top + ascent(fontPlex, labelSize)
	r.text(r.x0, labelBaseline, label, fontPlex, labelSize, 1, false)
	r.text(rightX, labelBaseline, rightLabel, fontPlex, labelSize, 1, false)

	valueTop := top + lineHeight(fontPlex, labelSize) + 3
	lines, size := fitWrapped(value, fontPlexBold, 23, 20, 0, leftW, 2)
	y := valueTop
	for _, line := range lines {
		r.text(r.x0, y+ascent(fontPlexBold, size), line, fontPlexBold, size, 0, false)
		y += lineHeight(fontPlexBold, size) + 1
	}
	leftH := len(lines)*lineHeight(fontPlexBold, size) + max(0, len(lines)-1)

	rm, rmSize := fitText(rightValue, fontPlexBold, 24, 20, 0, rightW)
	rightH := 0
	if rm != "" {
		r.text(rightX, valueTop+ascent(fontPlexBold, rmSize), rm, fontPlexBold, rmSize, 0, false)
		rightH = lineHeight(fontPlexBold, rmSize)
	}
	h := lineHeight(fontPlex, labelSize) + 3 + max(leftH, rightH)
	l.y = top + h + l.rowGap()
	r.dotted(r.x0, l.y, r.contentW, l.dottedHeight())
	l.y += l.dottedHeight()
}

func (l *layout) stackedField(label, value string, baseSize int) {
	r := l.r
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	top := l.y
	labelSize := 20
	r.text(r.x0, top+ascent(fontPlex, labelSize), label, fontPlex, labelSize, 1, false)
	labelGap := 4
	if l.detail {
		labelGap = 3
	}
	y := top + lineHeight(fontPlex, labelSize) + labelGap

	size := baseSize
	var lines []string
	for size = baseSize; size >= 20; size-- {
		lines = wrapText(value, fontPlexBold, size, 0, r.contentW)
		if len(lines) <= 2 {
			break
		}
	}
	if size < 20 {
		size = 20
		lines = wrapText(value, fontPlexBold, size, 0, r.contentW)
	}
	if len(lines) > 2 {
		lines = lines[:2]
	}
	for i := range lines {
		lines[i], _ = fitText(lines[i], fontPlexBold, size, 20, 0, r.contentW)
	}
	lineGap := 2
	if l.detail {
		lineGap = 1
	}
	for _, line := range lines {
		r.text(r.x0, y+ascent(fontPlexBold, size), line, fontPlexBold, size, 0, false)
		y += lineHeight(fontPlexBold, size) + lineGap
	}
	bottom := 4
	if l.detail {
		bottom = 3
	}
	l.y = y + bottom
	r.dotted(r.x0, l.y, r.contentW, l.dottedHeight())
	l.y += l.dottedHeight()
}

func (l *layout) band(text string, size int) {
	r := l.r
	h := dataBandHeight
	if l.detail {
		h = detailDataBandHeight
	}
	r.fill(r.x0, l.y, r.contentW, h, black)
	s, size := fitText(text, fontPlexBold, size, 20, 4, r.contentW-16)
	baseline := l.y + (h+ascent(fontPlexBold, size)-descent(fontPlexBold, size))/2
	r.textCentered(baseline, s, fontPlexBold, size, 4, true)
	l.y += h
}

func (l *layout) bandLines(lines []string, size int) {
	r := l.r
	lineH := lineHeight(fontPlexBold, size)
	h := 8 + len(lines)*lineH + 8
	r.fill(r.x0, l.y, r.contentW, h, black)
	y := l.y + 8
	for _, line := range lines {
		s, sz := fitText(line, fontPlexBold, size, 20, 1, r.contentW-16)
		r.textCentered(y+ascent(fontPlexBold, sz), s, fontPlexBold, sz, 1, true)
		y += lineH
	}
	l.y += h
}

func (l *layout) centeredLine(text string, size int) {
	r := l.r
	s, size := fitText(text, fontPlex, size, 20, 0, r.contentW)
	baseline := l.y + ascent(fontPlex, size)
	r.textCentered(baseline, s, fontPlex, size, 0, false)
	l.y = baseline + descent(fontPlex, size)
}

func (l *layout) footer(waiting int, patient, fallback bool) {
	r := l.r
	titleSize, noteSize, noteGap, after := 22, 20, 6, 12
	if l.detail {
		titleSize, noteSize, noteGap, after = 20, 18, 4, 6
	}
	h := lineHeight(fontPlexBold, titleSize) + noteGap + lineHeight(fontPlex, noteSize) + after
	if fallback {
		// A fallback number is blank in SIMPUS, so the paper must tell the
		// counter to register the saved identity. Both sheets carry it. One
		// line is enough; the non-active status is already on JAMINAN.
		title := "NOMOR BARU - DAFTAR DI LOKET"
		s, size := fitText(title, fontPlexBold, titleSize, 20, 0, r.contentW)
		r.textCentered(l.y+ascent(fontPlexBold, size), s, fontPlexBold, size, 0, false)
		l.y += lineHeight(fontPlexBold, size) + after
		return
	}
	if patient {
		line := fmt.Sprintf("Di depan Anda: %d antrian", waiting)
		s, size := fitText(line, fontPlexBold, titleSize, 20, 0, r.contentW)
		r.textCentered(l.y+ascent(fontPlexBold, size), s, fontPlexBold, size, 0, false)
		note := "Mohon tunggu sampai dipanggil"
		s2, size2 := fitText(note, fontPlex, noteSize, 20, 0, r.contentW)
		r.textCentered(l.y+lineHeight(fontPlexBold, titleSize)+noteGap+ascent(fontPlex, size2),
			s2, fontPlex, size2, 0, false)
	}
	l.y += h
}

// renderCard draws one sheet. Both sheets always reserve the same footer
// area, so the cut lines line up even though only the patient sheet has text.
func renderCard(c cardData, sheet sheetKind, opts renderOptions) renderedCard {
	if opts.WidthDots <= 0 {
		opts.WidthDots = 384
	}
	r := newRenderer(opts.WidthDots)

	variant := c.Variant
	if (c.Blank && !c.FallbackNonAktif) || strings.TrimSpace(c.PatientName) == "" {
		// A blank/new patient, or a card without a patient name, never gets
		// the patient-data block, even if a caller forces detail for preview.
		// The BPJS fallback keeps its saved identity on a detail card.
		variant = variantCompact
	}
	detail := variant == variantDetail

	// Top and bottom padding are shared: the user sees the same physical
	// margin on both cards. Detail-specific spacing starts below.
	l := &layout{r: r, y: 8, detail: detail}

	marker := "UNTUK PASIEN"
	if sheet == sheetStaff {
		marker = "UNTUK PETUGAS"
	}
	if c.Sample {
		marker = "CONTOH - TES CETAK"
	}
	l.marker(marker)
	markerGap := 20
	if detail {
		markerGap = 8
	}
	l.gap(markerGap)
	l.faskes(c.Faskes)
	faskesGap := 18
	if detail {
		faskesGap = 8
	}
	l.gap(faskesGap)
	l.centeredLabel("NOMOR ANTRIAN")
	labelGap := 8
	if detail {
		labelGap = 4
	}
	l.gap(labelGap)
	l.numberBox(c.Code)
	numberGap := 18
	if detail {
		numberGap = 8
	}
	l.gap(numberGap)

	if c.DryRun {
		l.bandLines([]string{"MODE UJI", "TIDAK TERSIMPAN DI SIMPUS"}, 20)
		l.gap(8)
	}
	if c.Registered {
		l.centeredLine("SUDAH TERDAFTAR HARI INI", 20)
		l.gap(6)
	}

	l.infoRow("RUANG", c.Room, 30)
	l.infoRow("DOKTER", c.Doctor, 26)
	if c.ShowLocation {
		l.infoRow("LOKASI", c.Location, 26)
	}
	clock := c.Time
	if detail {
		clock = c.TimeDetail
	}
	l.twoColRow("TANGGAL", c.Date, "JAM", clock)

	if detail {
		l.gap(8)
		l.band("DATA PASIEN", 22)
		l.gap(6)
		l.stackedField("NAMA", c.PatientName, 30)
		l.stackedPair("ALAMAT", c.Alamat, "NO. RM", c.NoRM)
		l.twoColRowWidths("TGL. LAHIR", c.BirthDate, "USIA", c.Age, detailRightWidth)
		l.infoRowWrap("JAMINAN", c.Guarantor, 24)
	}

	footerGap := 12
	if detail {
		footerGap = 6
	}
	l.gap(footerGap)
	l.footer(c.Waiting, sheet == sheetPatient, c.FallbackNonAktif)
	l.gap(6)
	r.cutLine(l.y)
	l.y += 8

	return renderedCard{Image: r.crop(l.y), Texts: r.texts}
}
