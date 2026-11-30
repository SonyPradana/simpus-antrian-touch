package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestPDFStructure keeps the hand-written PDF honest: every xref offset must
// point at its object, and every image stream must decompress to exactly the
// packed 1-bit size the dictionary advertises.
func TestPDFStructure(t *testing.T) {
	c := cardFromQueue(ticketResult(), &Config{}, time.Now())
	opts := renderOptions{WidthDots: 384}
	patient := renderCard(c, sheetPatient, opts).Image
	staff := renderCard(c, sheetStaff, opts).Image

	path := filepath.Join(t.TempDir(), "kartu.pdf")
	if err := writePDF(path, []*image.Gray{patient, staff}, 384); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	start := bytes.LastIndex(data, []byte("startxref"))
	if start < 0 {
		t.Fatal("startxref missing")
	}
	fields := bytes.Fields(data[start:])
	if len(fields) < 2 {
		t.Fatal("startxref value missing")
	}
	xrefOff, err := strconv.Atoi(string(fields[1]))
	if err != nil {
		t.Fatalf("startxref %q: %v", fields[1], err)
	}
	if xrefOff < 0 || xrefOff >= len(data) || !bytes.HasPrefix(data[xrefOff:], []byte("xref")) {
		t.Fatalf("startxref %d does not point at xref", xrefOff)
	}

	xref := data[xrefOff:]
	lines := bytes.Split(xref, []byte("\n"))
	if len(lines) < 3 {
		t.Fatal("xref too short")
	}
	counts := bytes.Fields(lines[1])
	if len(counts) != 2 {
		t.Fatalf("xref header %q", lines[1])
	}
	total, err := strconv.Atoi(string(counts[1]))
	if err != nil {
		t.Fatal(err)
	}
	for id := 1; id < total; id++ {
		line := lines[2+id]
		if len(line) < 10 {
			t.Fatalf("xref entry %d: %q", id, line)
		}
		off, err := strconv.Atoi(string(line[:10]))
		if err != nil {
			t.Fatalf("xref entry %d: %v", id, err)
		}
		want := fmt.Sprintf("%d 0 obj", id)
		if !bytes.HasPrefix(data[off:], []byte(want)) {
			t.Fatalf("xref entry %d points at %q, want %q", id, data[off:off+20], want)
		}
	}

	// Every image dictionary says Width/Height; the Flate stream must hold
	// exactly (width+7)/8*height bytes.
	rest := data
	for {
		i := bytes.Index(rest, []byte("/Subtype /Image"))
		if i < 0 {
			break
		}
		rest = rest[i:]
		w, h := pdfImageSize(t, rest)
		stream := bytes.Index(rest, []byte("stream\n"))
		if stream < 0 {
			t.Fatal("image stream missing")
		}
		stream += len("stream\n")
		end := bytes.Index(rest[stream:], []byte("\nendstream"))
		if end < 0 {
			t.Fatal("image endstream missing")
		}
		raw, err := io.ReadAll(mustZlib(t, rest[stream:stream+end]))
		if err != nil {
			t.Fatal(err)
		}
		want := ((w + 7) / 8) * h
		if len(raw) != want {
			t.Errorf("image %dx%d: %d bytes, want %d", w, h, len(raw), want)
		}
		rest = rest[stream+end:]
	}
}

func pdfImageSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	w := pdfInt(t, data, "/Width ")
	h := pdfInt(t, data, "/Height ")
	return w, h
}

func pdfInt(t *testing.T, data []byte, key string) int {
	t.Helper()
	i := bytes.Index(data, []byte(key))
	if i < 0 {
		t.Fatalf("%s missing", key)
	}
	fields := bytes.Fields(data[i+len(key):])
	if len(fields) == 0 {
		t.Fatalf("%s value missing", key)
	}
	v, err := strconv.Atoi(string(fields[0]))
	if err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return v
}

func mustZlib(t *testing.T, data []byte) io.Reader {
	t.Helper()
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return r
}
