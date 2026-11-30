package main

import (
	"bytes"
	"image"
)

var (
	escInit    = []byte{0x1B, 0x40}                               // reset
	escFeedCut = []byte{0x1B, 0x64, 0x04, 0x1D, 0x56, 0x42, 0x00} // feed 4 lines, partial cut
)

// pack1Bit turns a grayscale image into the packed 1-bit rows used by both
// ESC/POS raster images and PDF image XObjects. With blackIsOne, a black dot
// is a 1 bit (ESC/POS); with false, a white dot is a 1 bit (DeviceGray PDF).
func pack1Bit(img *image.Gray, blackIsOne bool) []byte {
	b := img.Bounds()
	stride := (b.Dx() + 7) / 8
	out := make([]byte, stride*b.Dy())
	for y := 0; y < b.Dy(); y++ {
		row := out[y*stride : (y+1)*stride]
		for x := 0; x < b.Dx(); x++ {
			blackDot := img.GrayAt(b.Min.X+x, b.Min.Y+y).Y < 128
			bit := blackDot == blackIsOne
			if bit {
				row[x/8] |= 1 << (7 - uint(x%8))
			}
		}
	}
	return out
}

// encodeRaster wraps one bitmap in a GS v 0 raster command.
func encodeRaster(img *image.Gray) []byte {
	b := img.Bounds()
	stride := (b.Dx() + 7) / 8
	var out bytes.Buffer
	out.Write([]byte{
		0x1D, 0x76, 0x30, 0x00,
		byte(stride & 0xFF), byte(stride >> 8),
		byte(b.Dy() & 0xFF), byte(b.Dy() >> 8),
	})
	out.Write(pack1Bit(img, true))
	return out.Bytes()
}

// cropPrintable removes the 28-dot design margins. The remaining width is
// what the 384-dot print head can actually put on paper.
func cropPrintable(img *image.Gray, margin, widthDots int) *image.Gray {
	b := img.Bounds()
	x0 := b.Min.X + margin
	if x0 > b.Max.X {
		x0 = b.Max.X
	}
	x1 := x0 + widthDots
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	return img.SubImage(image.Rect(x0, b.Min.Y, x1, b.Max.Y)).(*image.Gray)
}

// encodeCardJob builds the complete two-sheet job: patient, cut, staff, cut.
// The number is rendered from one cardData, so both sheets always match.
func encodeCardJob(c cardData, opts renderOptions) []byte {
	if opts.WidthDots <= 0 {
		opts.WidthDots = 384
	}
	patient := renderCard(c, sheetPatient, opts).Image
	staff := renderCard(c, sheetStaff, opts).Image

	var out bytes.Buffer
	out.Write(escInit)
	out.Write(encodeRaster(cropPrintable(patient, cardMargin, opts.WidthDots)))
	out.Write(escFeedCut)
	out.Write(encodeRaster(cropPrintable(staff, cardMargin, opts.WidthDots)))
	out.Write(escFeedCut)
	return out.Bytes()
}
