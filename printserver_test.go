package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakePrintTarget records jobs so tests can assert what the server sent. It
// reuses the kiosk test's fakePrintTarget shape: same interface, own error.
type fakePrintTarget struct {
	jobs  [][]byte
	calls int
	err   error
}

func (p *fakePrintTarget) Print(job []byte, copies int) error {
	p.calls++
	if p.err != nil {
		return p.err
	}
	p.jobs = append(p.jobs, append([]byte(nil), job...))
	return nil
}

func (p *fakePrintTarget) String() string { return "printer tes" }

// testLogger writes nowhere: tests must not scatter log files, and the file
// handle is closed so TempDir cleanup never races an open writer.
func testLogger(t *testing.T) *Logger {
	t.Helper()
	lg := NewLogger(t.TempDir())
	t.Cleanup(lg.Close)
	return lg
}

func printTestConfig(apiKey string) *Config {
	return &Config{
		Print: PrintConfig{
			PrinterName: "FAKE",
			Puskesmas:   "UPTD PUSKESMAS LEREP",
			WidthDots:   384,
			Copies:      1,
		},
		PrintServer: PrintServerConfig{Addr: ":8081", APIKey: apiKey},
	}
}

func printQueueResult(code string) *QueueResult {
	return &QueueResult{
		Mode: "registration",
		Patient: &Patient{
			NoRM:         "000123",
			Nama:         "Suparman",
			Alamat:       "Dusun Keji RT 02 RW 03, Desa Keji",
			TanggalLahir: "1948-05-12",
			JenisPasien:  "BPJS NON PBI FASKES LUAR",
			IsBPJS:       true,
		},
		BPJS:   &BPJSStatus{IsBPJS: true, NamaProvider: "Lerep"},
		Poli:   Poli{ID: "1", Nama: "Poli Umum", Prefix: "A"},
		Dokter: Doctor{KodeDokter: "D1", NamaDokter: "dr. Contoh"},
		Queue: Queue{
			Kode:    code,
			Tanggal: "2026-12-02",
			Waktu:   "2026-12-02 08:14:32",
		},
		Lokasi: "Puskesmas Induk",
	}
}

func printServerRequest(t *testing.T, s *printServer, method, path, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if key != "" {
		req.Header.Set("X-API-Key", key)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestPrintServerHealthz(t *testing.T) {
	s := newPrintServer(printTestConfig("secret"), testLogger(t), &fakePrintTarget{})

	rec := printServerRequest(t, s, http.MethodGet, "/healthz", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}
	var body struct {
		Status string `json:"status"`
		DB     string `json:"db"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("healthz body: %v", err)
	}
	// The client treats db:"ok" as "ready"; there is no database here, so the
	// field reports the absence of a database dependency.
	if body.Status != "ok" || body.DB != "ok" {
		t.Fatalf("healthz = %+v, want status ok and db ok", body)
	}
}

func TestPrintServerRequiresAPIKey(t *testing.T) {
	s := newPrintServer(printTestConfig("secret"), testLogger(t), &fakePrintTarget{})

	rec := printServerRequest(t, s, http.MethodPost, "/api/print", "", `{"kode":"A001"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing key status = %d, want 401", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "UNAUTHORIZED") {
		t.Fatalf("missing key body = %s, want UNAUTHORIZED", rec.Body.String())
	}

	rec = printServerRequest(t, s, http.MethodPost, "/api/print", "wrong", `{"kode":"A001"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong key status = %d, want 401", rec.Code)
	}
}

func TestPrintServerPrintsCard(t *testing.T) {
	prn := &fakePrintTarget{}
	s := newPrintServer(printTestConfig("secret"), testLogger(t), prn)
	body, err := json.Marshal(printRequest{Kode: "A001", Queue: printQueueResult("A001")})
	if err != nil {
		t.Fatal(err)
	}

	rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("print status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if prn.calls != 1 {
		t.Fatalf("printer calls = %d, want 1", prn.calls)
	}
	if len(prn.jobs) != 1 || len(prn.jobs[0]) == 0 {
		t.Fatalf("printer job missing or empty")
	}

	var result printResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("print body: %v", err)
	}
	if result.Kode != "A001" || result.RowsChanged != 1 || result.Printer != "tercetak" {
		t.Fatalf("print result = %+v", result)
	}
}

func TestPrintServerAcceptsDetailedPatientFields(t *testing.T) {
	prn := &fakePrintTarget{}
	s := newPrintServer(printTestConfig("secret"), testLogger(t), prn)

	body := `{"kode":"A001","queue":{` +
		`"mode":"registration",` +
		`"patient":{"no_rm":"000123","nama":"Suparman","alamat":"Dusun Keji",` +
		`"jenis_pasien":"BPJS NON PBI FASKES LUAR","is_bpjs":true},` +
		`"poli":{"id":"1","nama":"Poli Umum","prefix":"A"},` +
		`"dokter":{"kode_dokter":"D1","nama_dokter":"dr. Contoh"},` +
		`"antrian":{"kode":"A001","tanggal":"2026-12-02","waktu":"2026-12-02 08:14:32"},` +
		`"lokasi":"Puskesmas Induk","dry_run":false,"sudah_terdaftar":false}}`
	rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if prn.calls != 1 {
		t.Fatalf("printer calls = %d, want 1", prn.calls)
	}
}

func TestPrintServerDuplicateAndForce(t *testing.T) {
	prn := &fakePrintTarget{}
	s := newPrintServer(printTestConfig("secret"), testLogger(t), prn)
	body, err := json.Marshal(printRequest{Kode: "A001", Queue: printQueueResult("A001")})
	if err != nil {
		t.Fatal(err)
	}

	if rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body)); rec.Code != http.StatusOK {
		t.Fatalf("first print status = %d", rec.Code)
	}
	rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body))
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate status = %d, want 409", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "ALREADY_PRINTED") {
		t.Fatalf("duplicate body = %s, want ALREADY_PRINTED", rec.Body.String())
	}
	if prn.calls != 1 {
		t.Fatalf("printer calls = %d, want 1", prn.calls)
	}

	forceBody, err := json.Marshal(printRequest{Kode: "A001", Force: true, Queue: printQueueResult("A001")})
	if err != nil {
		t.Fatal(err)
	}
	rec = printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(forceBody))
	if rec.Code != http.StatusOK {
		t.Fatalf("force status = %d, want 200", rec.Code)
	}
	if prn.calls != 2 {
		t.Fatalf("printer calls after force = %d, want 2", prn.calls)
	}
}

func TestPrintServerValidation(t *testing.T) {
	prn := &fakePrintTarget{}
	s := newPrintServer(printTestConfig("secret"), testLogger(t), prn)

	tests := []struct {
		name string
		body string
		want int
		code string
	}{
		{"empty kode", `{"kode":"  "}`, http.StatusBadRequest, "INVALID_REQUEST"},
		{"unknown field", `{"kode":"A001","extra":1}`, http.StatusBadRequest, "INVALID_REQUEST"},
		{"broken json", `{`, http.StatusBadRequest, "INVALID_REQUEST"},
		{"missing queue", `{"kode":"A001"}`, http.StatusUnprocessableEntity, "QUEUE_DATA_MISSING"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", tt.body)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), tt.code) {
				t.Fatalf("body = %s, want %s", rec.Body.String(), tt.code)
			}
		})
	}
	if prn.calls != 0 {
		t.Fatalf("printer calls = %d, want 0", prn.calls)
	}
}

func TestPrintServerWithoutPrinter(t *testing.T) {
	s := newPrintServer(printTestConfig("secret"), testLogger(t), nil)
	body, err := json.Marshal(printRequest{Kode: "A001", Queue: printQueueResult("A001")})
	if err != nil {
		t.Fatal(err)
	}

	rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "PRINT_NOT_CONFIGURED") {
		t.Fatalf("body = %s, want PRINT_NOT_CONFIGURED", rec.Body.String())
	}
}

func TestPrintServerPrinterFailure(t *testing.T) {
	prn := &fakePrintTarget{err: errors.New("printer offline")}
	s := newPrintServer(printTestConfig("secret"), testLogger(t), prn)
	body, err := json.Marshal(printRequest{Kode: "A001", Queue: printQueueResult("A001")})
	if err != nil {
		t.Fatal(err)
	}

	rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "PRINT_FAILED") {
		t.Fatalf("body = %s, want PRINT_FAILED", rec.Body.String())
	}
	// A failed job must not count as printed, so a retry can succeed.
	rec = printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("retry status = %d, want 502 (still failing)", rec.Code)
	}
}

func TestPrintServerStatus(t *testing.T) {
	prn := &fakePrintTarget{}
	s := newPrintServer(printTestConfig("secret"), testLogger(t), prn)
	body, err := json.Marshal(printRequest{Kode: "A001", Queue: printQueueResult("A001")})
	if err != nil {
		t.Fatal(err)
	}

	// Before any print the code is unknown to this kiosk: 404, not a fake
	// "menunggu". The registry only holds what was printed since start.
	rec := printServerRequest(t, s, http.MethodGet, "/api/print/A001", "secret", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status before print = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "QUEUE_NOT_FOUND") {
		t.Fatalf("status before print body = %s, want QUEUE_NOT_FOUND", rec.Body.String())
	}

	if rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body)); rec.Code != http.StatusOK {
		t.Fatalf("print status = %d", rec.Code)
	}
	rec = printServerRequest(t, s, http.MethodGet, "/api/print/A001", "secret", "")
	var st statusResult
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Printer != "tercetak" || !st.BirthDateValid {
		t.Fatalf("status after print = %+v", st)
	}
	if st.Kode != "A001" || st.UnitID != "Pendaftaran" {
		t.Fatalf("status shape = %+v", st)
	}
}

func TestPrintServerCardMatchesKiosk(t *testing.T) {
	prn := &fakePrintTarget{}
	s := newPrintServer(printTestConfig("secret"), testLogger(t), prn)
	fixed := time.Date(2026, 12, 2, 8, 14, 32, 0, time.Local)
	s.now = func() time.Time { return fixed }

	body, err := json.Marshal(printRequest{Kode: "A001", Queue: printQueueResult("A001")})
	if err != nil {
		t.Fatal(err)
	}
	if rec := printServerRequest(t, s, http.MethodPost, "/api/print", "secret", string(body)); rec.Code != http.StatusOK {
		t.Fatalf("print status = %d", rec.Code)
	}

	// The card must come from the same renderer the kiosk uses: same input,
	// same bytes as a direct encodeCardJob call.
	card := cardFromQueue(printQueueResult("A001"), printTestConfig("secret"), fixed)
	want := encodeCardJob(card, s.opts, s.job)
	if len(prn.jobs) != 1 || string(prn.jobs[0]) != string(want) {
		t.Fatalf("printed job differs from kiosk rendering")
	}
}

func TestPrintServerConfigValidation(t *testing.T) {
	tests := []struct {
		name    string
		cfg     *Config
		want    string
		wantErr bool
	}{
		{"off by default", &Config{}, "", false},
		{"addr without key", &Config{PrintServer: PrintServerConfig{Addr: ":8081"}}, "", true},
		{"addr with key", &Config{PrintServer: PrintServerConfig{Addr: ":8081", APIKey: "k"}}, ":8081", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr, err := tt.cfg.printServerEnabled()
			if tt.wantErr && err == nil {
				t.Fatalf("want error, got addr %q", addr)
			}
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("want addr %q, got error %v", tt.want, err)
				}
				if addr != tt.want {
					t.Fatalf("addr = %q, want %q", addr, tt.want)
				}
			}
		})
	}
}
