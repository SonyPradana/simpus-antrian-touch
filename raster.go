package main

import (
	"bytes"
	"image"
)

var (
	escInit = []byte{0x1B, 0x40} // reset
	// escCut is GS V 66 0: feed paper to the cutter, then make a partial cut.
	// The feed-to-cutter movement is hardware, not a configurable margin.
	escCut = []byte{0x1D, 0x56, 0x42, 0x00}
)

// escFeed prints and feeds n lines (ESC d n). n is one byte; the caller clamps
// it to the small range staff can tune without wasting paper.
func escFeed(lines int) []byte {
	if lines < 0 {
		lines = 0
	}
	return []byte{0x1B, 0x64, byte(lines)}
}

// escFeedDots feeds n dots before a cut (ESC J n). It is used instead of
// escFeed when the bottom margin must be exact: 8 dots = 1 mm at 203 dpi.
func escFeedDots(dots int) []byte {
	if dots < 0 {
		dots = 0
	}
	return []byte{0x1B, 0x4A, byte(dots)}
}

// escReverseFeed pulls the paper back n dots (ESC K n). Support varies by
// printer; it is only sent when backfeed_dots is explicitly enabled. The
// command carries one byte, so 255 dots is the ceiling. The POS-80 family is
// about 10.5 mm (roughly 85 dots) from head to cutter, which is why the old
// 48-dot cap could not remove the blank above the card.
func escReverseFeed(dots int) []byte {
	if dots < 0 {
		dots = 0
	}
	return []byte{0x1B, 0x4B, byte(dots)}
}

// cardJobOptions controls the paper handling around the rendered bitmaps, not
// the bitmaps themselves. FeedDots, when set, replaces FeedLines for an exact
// bottom margin; CutAtEnd removes the cut between the patient and staff sheets.
type cardJobOptions struct {
	FeedLines    int
	FeedDots     int
	BackfeedDots int
	CutAtEnd     bool
}

func (o cardJobOptions) normalized() cardJobOptions {
	if o.FeedLines < 1 {
		o.FeedLines = 1
	}
	if o.FeedLines > 8 {
		o.FeedLines = 8
	}
	if o.FeedDots < 0 {
		o.FeedDots = 0
	}
	if o.FeedDots > 255 {
		o.FeedDots = 255
	}
	if o.BackfeedDots < 0 {
		o.BackfeedDots = 0
	}
	if o.BackfeedDots > 255 {
		o.BackfeedDots = 255
	}
	return o
}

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

// encodeCardJob builds the complete two-sheet job: patient, optional cut,
// staff, cut. The number is rendered from one cardData, so both sheets always
// match. In cut_mode "end" the strip is cut once after the staff sheet.
func encodeCardJob(c cardData, opts renderOptions, job cardJobOptions) []byte {
	if opts.WidthDots <= 0 {
		opts.WidthDots = 384
	}
	job = job.normalized()
	patient := renderCard(c, sheetPatient, opts).Image
	staff := renderCard(c, sheetStaff, opts).Image

	var out bytes.Buffer
	out.Write(escInit)
	writeSheet := func(img *image.Gray) {
		if job.BackfeedDots > 0 {
			out.Write(escReverseFeed(job.BackfeedDots))
		}
		out.Write(encodeRaster(cropPrintable(img, cardMargin, opts.WidthDots)))
	}
	writeFeed := func() {
		if job.FeedDots > 0 {
			out.Write(escFeedDots(job.FeedDots))
			return
		}
		out.Write(escFeed(job.FeedLines))
	}

	writeSheet(patient)
	if job.CutAtEnd {
		// Do not reverse-feed the already printed patient sheet back through
		// the head: only the first sheet follows a cut in this mode.
		job.BackfeedDots = 0
	} else {
		writeFeed()
		out.Write(escCut)
	}
	writeSheet(staff)
	writeFeed()
	out.Write(escCut)
	return out.Bytes()
}
