package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// utf8BOM is the byte order mark that Notepad and PowerShell add when writing
// UTF-8. JSON does not allow it.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// Config is read from config.json next to the exe. Every value has a default
// so the kiosk can still open even if the file is incomplete.
type Config struct {
	ServerURL  string `json:"server_url"`
	APIKey     string `json:"api_key"`
	PoscheckID string `json:"poscheck_id"`
	PetugasID  string `json:"petugas_id"`
	// Theme selects the kiosk palette in theme.go. Empty or unknown values
	// fall back to "lotus-terang"; the choice can become a staff setting
	// later without changing the screens.
	Theme string `json:"theme"`
	// Mock uses made-up data in memory, to develop screens without a server
	// and without a database.
	Mock bool `json:"mock"`
	// Windowed uses a normal window that can be resized and closed. For
	// development only; default false means full-screen kiosk.
	Windowed bool `json:"windowed"`
	// DryRun sends dry_run=true to the server: the queue number is computed,
	// but no row is written to the database. Used when testing the kiosk
	// against the production server. Default false = take a real number.
	DryRun bool `json:"dry_run"`
	// TicketResetSeconds is how long the number screen waits before returning
	// to the start. Default 10; values below 5 are raised to 5; zero, negative
	// and non-numeric values use the default. A bad value never stops the
	// kiosk from loading its config.
	TicketResetSeconds ticketResetValue `json:"ticket_reset_seconds"`
	// Print configures the raster queue card. Empty printer_name means
	// printing is off: the number still shows on screen and nothing is
	// printed.
	Print PrintConfig `json:"print"`
	// PrintServer exposes the print API to other apps on the network, the way
	// simpus-antrian-terminal used to. Empty addr means the server is off:
	// the kiosk then only prints its own cards.
	PrintServer PrintServerConfig `json:"print_server"`
	// Printer is the pre-0.4 configuration. It is read as a fallback so an
	// existing config.json keeps printing after an update.
	Printer PrinterConfig `json:"printer"`
	// Autostart puts the kiosk in the Windows Run key, so it opens by itself
	// after a reboot or a power cut. Default false: a development copy must
	// not install itself on the machine. See autostart.go for why this is not
	// the same as auto-login.
	Autostart bool `json:"autostart"`
}

// PrintConfig is the card printer. width_dots is the printable area of the
// head: 384 for 58 mm paper at 203 dpi. The compact/detail layout is chosen
// from the queue data, not from a config switch.
type PrintConfig struct {
	// PrinterName is the printer's name in Windows, character for character.
	// Empty means printing is off, which is the default.
	// `Get-Printer | Select-Object Name` lists the candidates.
	PrinterName string `json:"printer_name"`
	// Puskesmas is the local puskesmas name printed at the top of every
	// card. It is deployment data, never the BPJS provider name.
	Puskesmas string `json:"puskesmas"`
	// Faskes is the legacy name for Puskesmas, kept so an existing
	// config.json keeps its header after an update.
	Faskes string `json:"faskes"`
	// WidthDots is the printable width in dots. Default 384 (58 mm, 203 dpi).
	WidthDots int `json:"width_dots"`
	// Copies is how many two-sheet sets are printed. Default 1.
	Copies int `json:"copies"`
	// FeedLines is the legacy bottom feed in lines. It is used only when
	// FeedDots is 0. Default 1; raise it when the cutter clips the last
	// printed row.
	FeedLines int `json:"feed_lines"`
	// FeedDots is the bottom feed in printer dots before each cut. When set
	// it replaces FeedLines, so the card length can be kept inside the paper
	// budget: 8 dots = 1 mm at 203 dpi, so 16 = 2 mm. Default 0 = use
	// FeedLines.
	FeedDots int `json:"feed_dots"`
	// BackfeedDots reverses the paper before a sheet so the leading edge
	// sits closer to the print head, reducing the blank at the top. Default
	// 0 = off, which is the chosen setting for this POS-80C: ESC K had only
	// a slight effect, and the 17 mm head-to-cutter gap is a printer limit.
	// Only enable it on printers that support reverse feed.
	BackfeedDots int `json:"backfeed_dots"`
	// CutMode is "each" (default) to cut after every sheet, or "end" to cut
	// once after the staff sheet. "end" removes one hardware margin but the
	// patient sheet must be torn off by hand.
	CutMode string `json:"cut_mode"`
	// ShowLokasi prints the LOKASI row (the poscheck name). Default false:
	// staff asked for a card without it, but the row is kept in the data and
	// can be switched back on from config.json without a rebuild.
	ShowLokasi bool `json:"show_lokasi"`
}

// PrinterConfig is the old receipt printer configuration, kept only so an
// existing config.json does not stop printing after the update.
type PrinterConfig struct {
	Name   string `json:"name"`
	Width  int    `json:"width"`
	Copies int    `json:"copies"`
}

// PrintServerConfig is the print API served to other apps, replacing
// simpus-antrian-terminal. Addr follows the same convention as printer_name:
// empty is off, so there is no second switch to fall out of step.
type PrintServerConfig struct {
	// Addr is the listen address, for example `:8081`. Empty means off.
	Addr string `json:"addr"`
	// APIKey is the secret clients send as X-API-Key. Required when addr is
	// set; an empty key makes every request answer 401.
	APIKey string `json:"api_key"`
}

// printWidthDots normalises the printable width. It is clamped to the
// supported 58–80 mm class and rounded down to a whole byte, which the raster
// command needs.
func (p *PrintConfig) printWidthDots() int {
	w := p.WidthDots
	if w < 256 || w > 576 {
		return 384
	}
	return w - w%8
}

func (p *PrintConfig) printCopies() int {
	if p.Copies < 1 {
		return 1
	}
	return p.Copies
}

// printPuskesmas returns the local name at the top of the card. The legacy
// faskes field is still read, but server data is never used: the BPJS provider
// name (`bpjs.nama_provider`) is a different thing and must not become the
// puskesmas header.
func (c *Config) printPuskesmas() string {
	if c == nil {
		return ""
	}
	if name := strings.TrimSpace(c.Print.Puskesmas); name != "" {
		return name
	}
	return strings.TrimSpace(c.Print.Faskes)
}

// printFeedLines is the number of blank lines before each cut. The minimum is
// 1: 0 would let the cutter slice through the last printed row on printers
// that do not feed to the cutting position themselves.
func (p *PrintConfig) printFeedLines() int {
	if p == nil || p.FeedLines < 1 {
		return 1
	}
	if p.FeedLines > 8 {
		return 8
	}
	return p.FeedLines
}

// printFeedDots is the precise bottom feed before a cut. 0 means "use the
// legacy FeedLines", so an old config keeps its old paper handling. The byte
// command ESC J n carries 0–255 dots.
func (p *PrintConfig) printFeedDots() int {
	if p == nil || p.FeedDots < 0 {
		return 0
	}
	if p.FeedDots > 255 {
		return 255
	}
	return p.FeedDots
}

// printBackfeedDots is sent as ESC K n, the reverse-feed command supported by
// many thermal printers, including the POS-80 family. 0 disables it. The
// ceiling is a whole byte (255 dots) because the head-to-cutter gap differs by
// model: 10.5 mm is about 85 dots, and the old 48-dot cap could not reach it.
func (p *PrintConfig) printBackfeedDots() int {
	if p == nil || p.BackfeedDots < 0 {
		return 0
	}
	if p.BackfeedDots > 255 {
		return 255
	}
	return p.BackfeedDots
}

// printCutAtEnd reports whether the job cuts once after the staff sheet
// instead of after every sheet.
func (p *PrintConfig) printCutAtEnd() bool {
	return p != nil && strings.EqualFold(strings.TrimSpace(p.CutMode), "end")
}

// cardJobOptions collects everything encodeCardJob needs beyond the bitmap.
func (c *Config) cardJobOptions() cardJobOptions {
	if c == nil {
		return cardJobOptions{FeedLines: 1}
	}
	return cardJobOptions{
		FeedLines:    c.Print.printFeedLines(),
		FeedDots:     c.Print.printFeedDots(),
		BackfeedDots: c.Print.printBackfeedDots(),
		CutAtEnd:     c.Print.printCutAtEnd(),
	}
}

const (
	defaultServerURL          = "http://localhost:8080"
	configFileName            = "config.json"
	defaultTicketResetSeconds = 10
	minTicketResetSeconds     = 5
)

// ticketResetValue reads ticket_reset_seconds without letting a mistyped value
// break the whole config file. Anything that is not a JSON integer becomes 0,
// which normalize turns into the default.
type ticketResetValue int

func (v *ticketResetValue) UnmarshalJSON(data []byte) error {
	var n int
	if err := json.Unmarshal(data, &n); err != nil {
		*v = 0
		return nil
	}
	*v = ticketResetValue(n)
	return nil
}

// ticketResetSeconds is the effective wait before the ticket screen resets.
func (c *Config) ticketResetSeconds() int {
	n := 0
	if c != nil {
		n = int(c.TicketResetSeconds)
	}
	if n <= 0 {
		return defaultTicketResetSeconds
	}
	if n < minTicketResetSeconds {
		return minTicketResetSeconds
	}
	return n
}

// LoadConfig reads config.json. Search order: CONFIG_FILE, exe folder,
// then the working folder (so `go run` and `go tool mygo dev` also work).
func LoadConfig() (*Config, string, error) {
	path, err := configPath()
	if err != nil {
		return nil, path, err
	}
	if env := strings.TrimSpace(os.Getenv("CONFIG_FILE")); env != "" && path == env {
		// An explicit CONFIG_FILE that does not exist must say so. Falling
		// through to the defaults would report "api_key is empty", which
		// sends staff looking at the file instead of at the path.
		if _, err := os.Stat(env); err != nil {
			return nil, env, fmt.Errorf("CONFIG_FILE tidak ditemukan: %s: %w", env, err)
		}
	}
	cfg := &Config{}
	var notFound string
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		// Windows Notepad writes UTF-8 with a BOM, and json.Unmarshal
		// rejects it. Staff will edit this file, so the BOM is dropped
		// silently rather than the kiosk refusing to start over something
		// they cannot see.
		data = bytes.TrimPrefix(data, utf8BOM)
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, path, fmt.Errorf("config.json rusak: %w", err)
		}
	case errors.Is(err, os.ErrNotExist):
		// New kiosk: use defaults, do not fail just because the file is absent.
		// Validation below still refuses mock=false with no key, and says
		// where it looked so the file is easy to put in the right place.
		notFound = path
	default:
		return nil, path, err
	}
	cfg.normalize()
	if err := cfg.validate(); err != nil {
		if notFound != "" {
			return nil, path, fmt.Errorf("%w (config.json tidak ditemukan di %s; salin config.example.json ke sana)", err, notFound)
		}
		return nil, path, err
	}
	return cfg, path, nil
}

func configPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("CONFIG_FILE")); p != "" {
		return p, nil
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), configFileName)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Join(wd, configFileName), nil
	}
	return configFileName, nil
}

// exeDir is the folder the running executable lives in. Feeding log files
// through the current directory instead would drop them into wherever the
// shortcut or Task Scheduler happened to start us.
func exeDir() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(exe)
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

func (c *Config) normalize() {
	c.ServerURL = strings.TrimRight(strings.TrimSpace(c.ServerURL), "/")
	if c.ServerURL == "" {
		c.ServerURL = defaultServerURL
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.PoscheckID = strings.TrimSpace(c.PoscheckID)
	c.PetugasID = strings.TrimSpace(c.PetugasID)
	c.Theme = themeNameOrDefault(c.Theme)
	c.TicketResetSeconds = ticketResetValue(c.ticketResetSeconds())

	c.Print.PrinterName = strings.TrimSpace(c.Print.PrinterName)
	c.Print.Puskesmas = strings.TrimSpace(c.Print.Puskesmas)
	c.Print.Faskes = strings.TrimSpace(c.Print.Faskes)
	c.Print.CutMode = strings.ToLower(strings.TrimSpace(c.Print.CutMode))
	if c.Print.CutMode != "end" {
		c.Print.CutMode = "each"
	}
	if c.Print.FeedLines < 1 {
		c.Print.FeedLines = 1
	}
	if c.Print.FeedLines > 8 {
		c.Print.FeedLines = 8
	}
	if c.Print.FeedDots < 0 {
		c.Print.FeedDots = 0
	}
	if c.Print.FeedDots > 255 {
		c.Print.FeedDots = 255
	}
	if c.Print.BackfeedDots < 0 {
		c.Print.BackfeedDots = 0
	}
	if c.Print.BackfeedDots > 255 {
		c.Print.BackfeedDots = 255
	}
	c.PrintServer.Addr = strings.TrimSpace(c.PrintServer.Addr)
	c.PrintServer.APIKey = strings.TrimSpace(c.PrintServer.APIKey)
	if c.Print.WidthDots == 0 {
		c.Print.WidthDots = 384
	}
	if c.Print.WidthDots < 256 || c.Print.WidthDots > 576 {
		c.Print.WidthDots = 384
	}
	c.Print.WidthDots -= c.Print.WidthDots % 8
	if c.Print.Copies == 0 && c.Printer.Copies > 0 {
		c.Print.Copies = c.Printer.Copies
	}
	if c.Print.Copies < 1 {
		c.Print.Copies = 1
	}

	// A trailing space in the printer name is invisible in a text editor but
	// makes OpenPrinter fail, so it is dropped here. The old printer object
	// is only a fallback for configurations written before the print object.
	c.Printer.Name = strings.TrimSpace(c.Printer.Name)
	if c.Print.PrinterName == "" {
		c.Print.PrinterName = c.Printer.Name
	}
}

func (c *Config) validate() error {
	if c.Mock {
		return nil
	}
	if c.APIKey == "" {
		return errors.New("api_key kosong: isi config.json atau set mock=true")
	}
	if c.PoscheckID == "" {
		return errors.New("poscheck_id kosong: isi config.json")
	}
	return nil
}

// printServerEnabled says whether the print API should be served. A set addr
// with an empty api_key is refused here, not at request time: the operator
// must not discover the missing key from a client's 401.
func (c *Config) printServerEnabled() (string, error) {
	if c == nil || c.PrintServer.Addr == "" {
		return "", nil
	}
	if c.PrintServer.APIKey == "" {
		return "", errors.New("print_server.api_key kosong: isi config.json atau kosongkan print_server.addr")
	}
	return c.PrintServer.Addr, nil
}
