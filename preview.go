package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// runPreview is the no-printer test path. It writes PNGs for design review
// and a PDF per variant that mimics the 58 mm paper output.
func runPreview(args []string) error {
	fs := flag.NewFlagSet("preview", flag.ContinueOnError)
	out := fs.String("out", "preview", "folder keluaran")
	width := fs.Int("width", 384, "lebar cetak dalam dot")
	faskes := fs.String("faskes", "Puskesmas Lerep", "nama puskesmas di header")
	lokasi := fs.String("lokasi", "", "nilai baris LOKASI; kosong = sembunyikan seperti default")
	variant := fs.String("variant", "all", "detail, compact, atau all")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}

	now := time.Date(2026, 11, 24, 8, 14, 0, 0, time.Local)
	base := previewCard(*faskes, *lokasi, now)

	var variants []cardVariant
	switch *variant {
	case "detail":
		variants = []cardVariant{variantDetail}
	case "compact":
		variants = []cardVariant{variantCompact}
	default:
		variants = []cardVariant{variantDetail, variantCompact}
	}

	for _, v := range variants {
		c := base
		c.Variant = v
		opts := renderOptions{WidthDots: *width}
		if err := writePreviewSet(*out, "kartu-"+v.String(), c, opts); err != nil {
			return err
		}
	}

	if *variant == "all" {
		blank := base
		blank.Blank = true
		blank.Variant = variantCompact
		blank.PatientName = ""
		blank.BirthDate = ""
		blank.Age = ""
		blank.NoRM = ""
		blank.Guarantor = ""
		if err := writePreviewSet(*out, "kartu-compact-blank", blank,
			renderOptions{WidthDots: *width}); err != nil {
			return err
		}

		fallback := base
		fallback.Blank = true
		fallback.FallbackNonAktif = true
		fallback.Guarantor = "BPJS PBI FASKES LUAR (NONAKTIF)"
		fallback.Variant = variantDetail
		if err := writePreviewSet(*out, "kartu-detail-bpjs-nonaktif", fallback,
			renderOptions{WidthDots: *width}); err != nil {
			return err
		}

		sample := sampleCard(&Config{Print: PrintConfig{
			Puskesmas:  *faskes,
			ShowLokasi: strings.TrimSpace(*lokasi) != "",
		}}, now)
		sample.Location = *lokasi
		sample.Variant = variantDetail
		if err := writePreviewSet(*out, "kartu-detail-contoh", sample,
			renderOptions{WidthDots: *width}); err != nil {
			return err
		}
	}

	fmt.Printf("preview ditulis ke %s\n", *out)
	return nil
}

func previewCard(faskes, lokasi string, now time.Time) cardData {
	return cardData{
		Code:         "A017",
		Faskes:       faskes,
		Room:         "Poli Umum",
		Doctor:       "dr. Contoh Nama",
		Location:     lokasi,
		ShowLocation: strings.TrimSpace(lokasi) != "",
		Date:         "24 Nov 2026",
		Time:         "08.14",
		TimeDetail:   "08.14.32",
		PatientName:  "SUPARMAN WIJAYA",
		BirthDate:    "12 Mei 1948",
		Age:          "78 tahun",
		NoRM:         "0012345",
		Alamat:       "Dusun Keji RT 02 RW 03, Desa Keji",
		Guarantor:    "BPJS PBI FASKES LUAR",
		Waiting:      12,
		PrintedAt:    now,
		Variant:      variantDetail,
	}
}

func writePreviewSet(dir, name string, c cardData, opts renderOptions) error {
	var sheets []*image.Gray
	for _, sheet := range []sheetKind{sheetPatient, sheetStaff} {
		card := renderCard(c, sheet, opts)
		sheets = append(sheets, card.Image)
		path := filepath.Join(dir, fmt.Sprintf("%s-%s.png", name, sheet))
		if err := writePNG(path, card.Image); err != nil {
			return err
		}
	}
	return writePDF(filepath.Join(dir, name+".pdf"), sheets, opts.WidthDots)
}

func writePNG(path string, img *image.Gray) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, toPaletted(img))
}

func toPaletted(img *image.Gray) *image.Paletted {
	b := img.Bounds()
	p := image.NewPaletted(b, color.Palette{color.Black, color.White})
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.GrayAt(x, y).Y < 128 {
				p.SetColorIndex(x, y, 0)
			} else {
				p.SetColorIndex(x, y, 1)
			}
		}
	}
	return p
}
