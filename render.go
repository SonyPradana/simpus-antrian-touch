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

func (r *renderer) line(x0, y0, x1, y1, thickness int) {
	dx := iabs(x1 - x0)
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	dy := -iabs(y1 - y0)
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx + dy
	for {
		r.fill(x0-thickness/2, y0-thickness/2, thickness, thickness, black)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func (r *renderer) ring(cx, cy, radius, thickness int) {
	inner := radius - thickness
	if inner < 0 {
		inner = 0
	}
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			d2 := x*x + y*y
			if d2 >= inner*inner && d2 <= radius*radius {
				r.set(cx+x, cy+y)
			}
		}
	}
}

func (r *renderer) scissors(x, y int) {
	r.line(x+2, y+3, x+18, y+12, 2)
	r.line(x+2, y+12, x+18, y+3, 2)
	r.ring(x+6, y+17, 4, 2)
	r.ring(x+15, y+17, 4, 2)
}

func (r *renderer) cutLine(y int) {
	r.scissors(r.x0, y-10)
	start := r.x0 + 28
	end := r.x0 + r.contentW
	for x := start; x < end; x += 14 {
		seg := 8
		if x+seg > end {
			seg = end - x
		}
		r.fill(x, y, seg, 3, black)
	}
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// layout walks down the card, one block at a time. The cursor is the top of
// the next block; every helper advances it.
type layout struct {
	r *renderer
	y int
}

func (l *layout) gap(n int) { l.y += n }

func (l *layout) marker(text string) {
	r := l.r
	r.strokeRect(r.x0, l.y, r.contentW, markerHeight, 3)
	size, spacing := 24, 8
	for size > 20 && measureText(text, fontPlexBold, size, spacing) > r.contentW-2*16 {
		if spacing > 2 {
			spacing -= 2
		} else {
			size--
		}
	}
	s, size := fitText(text, fontPlexBold, size, 20, spacing, r.contentW-2*16)
	baseline := l.y + (markerHeight+ascent(fontPlexBold, size)-descent(fontPlexBold, size))/2
	r.textCentered(baseline, s, fontPlexBold, size, spacing, false)
	l.y += markerHeight
}

func (l *layout) faskes(text string) {
	r := l.r
	s := strings.ToUpper(strings.TrimSpace(text))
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
	r.strokeRect(r.x0, l.y, r.contentW, numberBoxHeight, 4)
	maxW := r.contentW - 2*12 - 2*4
	s, size := fitText(code, fontArchivo, 112, 48, 0, maxW)
	baseline := l.y + (numberBoxHeight+ascent(fontArchivo, size)-descent(fontArchivo, size))/2
	r.textCentered(baseline, s, fontArchivo, size, 0, false)
	l.y += numberBoxHeight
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
	l.y = top + h + 8
	r.dotted(r.x0, l.y, r.contentW, 2)
	l.y += 2
}

func (l *layout) twoColRow(l1, v1, l2, v2 string) {
	r := l.r
	top := l.y
	colW := (r.contentW - twoColumnGap) / 2
	labelSize := 20
	labelBaseline := top + ascent(fontPlex, labelSize)
	r.text(r.x0, labelBaseline, l1, fontPlex, labelSize, 1, false)
	r.text(r.x0+colW+twoColumnGap, labelBaseline, l2, fontPlex, labelSize, 1, false)

	vTop := top + lineHeight(fontPlex, labelSize) + 4
	s1, size1 := fitText(v1, fontPlexBold, 26, 20, 0, colW)
	s2, size2 := fitText(v2, fontPlexBold, 26, 20, 0, colW)
	if s1 != "" {
		r.text(r.x0, vTop+ascent(fontPlexBold, size1), s1, fontPlexBold, size1, 0, false)
	}
	if s2 != "" {
		r.text(r.x0+colW+twoColumnGap, vTop+ascent(fontPlexBold, size2), s2, fontPlexBold, size2, 0, false)
	}
	h := lineHeight(fontPlex, labelSize) + 4 +
		max(lineHeight(fontPlexBold, size1), lineHeight(fontPlexBold, size2))
	l.y = top + h + 8
	r.dotted(r.x0, l.y, r.contentW, 2)
	l.y += 2
}

func (l *layout) stackedField(label, value string, baseSize int) {
	r := l.r
	top := l.y
	labelSize := 20
	r.text(r.x0, top+ascent(fontPlex, labelSize), label, fontPlex, labelSize, 1, false)
	y := top + lineHeight(fontPlex, labelSize) + 4

	value = strings.TrimSpace(value)
	size := baseSize
	var lines []string
	if value != "" {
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
	}
	for _, line := range lines {
		r.text(r.x0, y+ascent(fontPlexBold, size), line, fontPlexBold, size, 0, false)
		y += lineHeight(fontPlexBold, size) + 2
	}
	if len(lines) == 0 {
		y += lineHeight(fontPlexBold, size)
	}
	l.y = y + 4
	r.dotted(r.x0, l.y, r.contentW, 2)
	l.y += 2
}

func (l *layout) guaranteeRow(rm, guarantor string) {
	r := l.r
	top := l.y
	colW := (r.contentW - twoColumnGap) / 2
	labelSize := 20
	labelBaseline := top + ascent(fontPlex, labelSize)
	r.text(r.x0, labelBaseline, "NO. RM", fontPlex, labelSize, 1, false)
	r.text(r.x0+colW+twoColumnGap, labelBaseline, "JAMINAN", fontPlex, labelSize, 1, false)

	vTop := top + lineHeight(fontPlex, labelSize) + 4
	valueH := lineHeight(fontPlexBold, 26)
	s, size := fitText(rm, fontPlexBold, 26, 20, 0, colW)
	if s != "" {
		r.text(r.x0, vTop+ascent(fontPlexBold, size), s, fontPlexBold, size, 0, false)
	}

	x := r.x0 + colW + twoColumnGap
	h := valueH
	switch guarantor {
	case "BPJS":
		l.invertedLabel(x, vTop, "BPJS", 26)
		h = max(h, valueH+8)
	case "BPJS (nonaktif)":
		l.invertedLabel(x, vTop, "BPJS", 26)
		noteY := vTop + valueH + 8 + 2
		r.text(x, noteY+ascent(fontPlex, 20), "nonaktif", fontPlex, 20, 0, false)
		h = valueH + 8 + 2 + lineHeight(fontPlex, 20)
	default:
		s, size := fitText(guarantor, fontPlexBold, 26, 20, 0, colW)
		if s != "" {
			r.text(x, vTop+ascent(fontPlexBold, size), s, fontPlexBold, size, 0, false)
		}
	}

	l.y = vTop + h + 8
	r.dotted(r.x0, l.y, r.contentW, 2)
	l.y += 2
}

func (l *layout) invertedLabel(x, yTop int, text string, size int) {
	r := l.r
	w := measureText(text, fontPlexBold, size, 0)
	padX, padY := 6, 4
	h := lineHeight(fontPlexBold, size) + 2*padY
	r.fill(x, yTop, w+2*padX, h, black)
	r.text(x+padX, yTop+padY+ascent(fontPlexBold, size), text, fontPlexBold, size, 0, true)
}

func (l *layout) band(text string, size int) {
	r := l.r
	r.fill(r.x0, l.y, r.contentW, dataBandHeight, black)
	s, size := fitText(text, fontPlexBold, size, 20, 4, r.contentW-16)
	baseline := l.y + (dataBandHeight+ascent(fontPlexBold, size)-descent(fontPlexBold, size))/2
	r.textCentered(baseline, s, fontPlexBold, size, 4, true)
	l.y += dataBandHeight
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

func (l *layout) footer(waiting int, patient bool) {
	r := l.r
	h := lineHeight(fontPlexBold, 22) + 6 + lineHeight(fontPlex, 20) + 12
	if patient {
		line := fmt.Sprintf("Di depan Anda: %d antrian", waiting)
		s, size := fitText(line, fontPlexBold, 22, 20, 0, r.contentW)
		r.textCentered(l.y+ascent(fontPlexBold, size), s, fontPlexBold, size, 0, false)
		note := "Mohon tunggu sampai dipanggil"
		s2, size2 := fitText(note, fontPlex, 20, 20, 0, r.contentW)
		r.textCentered(l.y+lineHeight(fontPlexBold, 22)+6+ascent(fontPlex, size2),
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
	l := &layout{r: r, y: 12}

	variant := c.Variant
	if c.Blank || strings.TrimSpace(c.PatientName) == "" {
		// A blank/new patient, or a card without a patient name, never gets
		// the patient-data block, even if a caller forces detail for preview.
		variant = variantCompact
	}

	marker := "UNTUK PASIEN"
	if sheet == sheetStaff {
		marker = "UNTUK PETUGAS"
	}
	if c.Sample {
		marker = "CONTOH - TES CETAK"
	}
	l.marker(marker)
	l.gap(20)
	l.faskes(c.Faskes)
	l.gap(18)
	l.centeredLabel("NOMOR ANTRIAN")
	l.gap(8)
	l.numberBox(c.Code)
	l.gap(18)

	if c.DryRun {
		l.bandLines([]string{"MODE UJI", "TIDAK TERSIMPAN DI SIMPUS"}, 20)
		l.gap(8)
	}
	if c.Sample {
		l.bandLines([]string{"INI TES, BUKAN NOMOR ANTRIAN"}, 20)
		l.gap(8)
	}
	if c.Registered {
		l.centeredLine("SUDAH TERDAFTAR HARI INI", 20)
		l.gap(6)
	}

	l.infoRow("RUANG", c.Room, 30)
	l.infoRow("DOKTER", c.Doctor, 26)
	l.infoRow("LOKASI", c.Location, 26)
	clock := c.Time
	if variant == variantDetail {
		clock = c.TimeDetail
	}
	l.twoColRow("TANGGAL", c.Date, "JAM", clock)

	if variant == variantDetail {
		l.gap(16)
		l.band("DATA PASIEN", 22)
		l.gap(12)
		l.stackedField("NAMA", c.PatientName, 30)
		l.twoColRow("TGL. LAHIR", c.BirthDate, "USIA", c.Age)
		l.guaranteeRow(c.NoRM, c.Guarantor)
	}

	l.gap(12)
	l.footer(c.Waiting, sheet == sheetPatient)
	l.gap(12)
	r.cutLine(l.y)
	l.y += 12

	return renderedCard{Image: r.crop(l.y), Texts: r.texts}
}
