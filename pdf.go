package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"os"
	"strings"
)

// PDF preview is the no-printer test path: each sheet becomes one page with
// the printable raster centred exactly where a thermal printer would put it.
// At the default 384 dots the page is 58 mm wide, the 58 mm paper class.
// It is a preview, not a replacement for the ESC/POS job.
const (
	pdfDPI      = 203.0
	pdfMarginMM = 5.0
)

func writePDF(path string, sheets []*image.Gray, widthDots int) error {
	if len(sheets) == 0 {
		return fmt.Errorf("pdf: tidak ada halaman")
	}
	if widthDots <= 0 {
		widthDots = 384
	}

	const ptPerMM = 72.0 / 25.4
	// A 58 mm printer has a 48 mm printable head, so the paper is the raster
	// plus roughly 5 mm on each side. Deriving the page width keeps an 80 mm
	// configuration from being clipped by a hard-coded 58 mm page.
	paperWidthMM := float64(widthDots)/pdfDPI*25.4 + 2*pdfMarginMM
	pageW := paperWidthMM * ptPerMM
	imageW := float64(widthDots) / pdfDPI * 72.0
	imageX := (pageW - imageW) / 2

	maxHeight := 0
	for _, img := range sheets {
		if img.Bounds().Dy() > maxHeight {
			maxHeight = img.Bounds().Dy()
		}
	}
	pageH := float64(maxHeight) / pdfDPI * 72.0

	type pdfPage struct {
		pageID    int
		contentID int
		imageID   int
		image     *image.Gray
		data      []byte
	}

	pages := make([]pdfPage, 0, len(sheets))
	nextID := 3
	for _, img := range sheets {
		cropped := cropPrintable(img, cardMargin, widthDots)
		pages = append(pages, pdfPage{
			pageID:    nextID,
			contentID: nextID + 1,
			imageID:   nextID + 2,
			image:     cropped,
			data:      compressZlib(pack1Bit(cropped, false)),
		})
		nextID += 3
	}

	objects := map[int][]byte{}
	objects[1] = []byte("<< /Type /Catalog /Pages 2 0 R >>")
	kids := make([]string, 0, len(pages))
	for _, p := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", p.pageID))
	}
	objects[2] = []byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>",
		strings.Join(kids, " "), len(pages)))

	for _, p := range pages {
		b := p.image.Bounds()
		content := fmt.Sprintf("q\n%.2f 0 0 %.2f %.2f 0 cm\n/Im0 Do\nQ\n",
			imageW, float64(b.Dy())/pdfDPI*72.0, imageX)
		objects[p.contentID] = streamObject([]byte(content), "")
		objects[p.imageID] = streamObject(p.data, fmt.Sprintf(
			"/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 1 /Filter /FlateDecode",
			b.Dx(), b.Dy()))
		objects[p.pageID] = []byte(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Resources << /XObject << /Im0 %d 0 R >> >> /Contents %d 0 R >>",
			pageW, pageH, p.imageID, p.contentID))
	}

	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	maxID := nextID - 1
	offsets := make([]int, maxID+1)
	for id := 1; id <= maxID; id++ {
		body, ok := objects[id]
		if !ok {
			return fmt.Errorf("pdf: objek %d hilang", id)
		}
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", id)
		buf.Write(body)
		buf.WriteString("\nendobj\n")
	}

	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", maxID+1)
	buf.WriteString("0000000000 65535 f \n")
	for id := 1; id <= maxID; id++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		maxID+1, xref)
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

func streamObject(data []byte, extraDict string) []byte {
	var b bytes.Buffer
	b.WriteString("<< ")
	if extraDict != "" {
		b.WriteString(extraDict)
		b.WriteString(" ")
	}
	fmt.Fprintf(&b, "/Length %d >>\nstream\n", len(data))
	b.Write(data)
	b.WriteString("\nendstream")
	return b.Bytes()
}

func compressZlib(data []byte) []byte {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	_, _ = w.Write(data)
	_ = w.Close()
	return b.Bytes()
}
