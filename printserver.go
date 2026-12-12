package main

// Print server: the kiosk also serves the print API that simpus-antrian-client
// used to call on simpus-antrian-terminal. Same paths, same error shape, same
// duplicate guards — the client only moves its PRINT_API_BASE_URL.
//
// The difference is inside: the old terminal only wrote a `printer='medium'`
// flag to MySQL and left the printing to the legacy print server. Here there
// is no database at all. The client sends the full queue result it already
// holds from the APM response, the card is rendered by the same renderer the
// kiosk uses, and the bytes go straight to the thermal printer.

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// printMaxBodyBytes caps the request body. A full QueueResult with a
	// long patient name is a few kilobytes; 1 MiB leaves room to spare.
	printMaxBodyBytes = 1 << 20
	printAPIKeyHeader = "X-API-Key"
)

// printServer serves the print API next to the kiosk window. It reuses the
// kiosk's printer and render options, so one config.json controls both.
type printServer struct {
	cfg  *Config
	log  *Logger
	prn  printer
	opts renderOptions
	job  cardJobOptions
	now  func() time.Time

	// mu guards the in-memory print registry. The kiosk and the HTTP handler
	// share one printer, so the registry and the print job are serialised.
	mu      sync.Mutex
	printed map[string]bool
	// lastQueue keeps the most recent queue per code, so
	// `GET /api/print/{kode}` can answer tgl_lahir_valid without a database.
	lastQueue map[string]*QueueResult
}

func newPrintServer(cfg *Config, lg *Logger, prn printer) *printServer {
	return &printServer{
		cfg:       cfg,
		log:       lg,
		prn:       prn,
		opts:      renderOptions{WidthDots: cfg.Print.printWidthDots()},
		job:       cfg.cardJobOptions(),
		now:       time.Now,
		printed:   make(map[string]bool),
		lastQueue: make(map[string]*QueueResult),
	}
}

// printRequest is the body of `POST /api/print`. `kode` and `force` keep the
// old terminal contract; `queue` is the APM queue result the client already
// holds. Without `queue` only the compact card can be printed.
type printRequest struct {
	Kode  string       `json:"kode"`
	Force bool         `json:"force,omitempty"`
	Queue *QueueResult `json:"queue,omitempty"`
}

// printResult mirrors the old terminal's response shape. `rows_terubah` is
// always 1 on success: the job went to the printer, which is what the flag
// used to promise.
type printResult struct {
	Kode        string `json:"kode"`
	UnitID      string `json:"unit_id"`
	Tanggal     string `json:"tanggal"`
	Printer     string `json:"printer"`
	RowsChanged int64  `json:"rows_terubah"`
	Force       bool   `json:"force,omitempty"`
}

// statusResult mirrors `GET /api/print/{kode}` from the old terminal.
type statusResult struct {
	Kode           string `json:"kode"`
	UnitID         string `json:"unit_id"`
	Tanggal        string `json:"tanggal"`
	Printer        string `json:"printer"`
	BirthDateValid bool   `json:"tgl_lahir_valid"`
}
type printError struct {
	Status  int
	Code    string
	Message string
}

func (e *printError) Error() string { return e.Message }

func printErr(status int, code, format string, args ...any) *printError {
	return &printError{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

var (
	errPrintUnauthorized  = printErr(http.StatusUnauthorized, "UNAUTHORIZED", "X-API-Key is missing or invalid")
	errPrintNotConfigured = printErr(http.StatusServiceUnavailable, "PRINT_NOT_CONFIGURED", "no printer is configured on this kiosk")
	errPrintNoQueue       = printErr(http.StatusUnprocessableEntity, "QUEUE_DATA_MISSING", "queue data is required to print the card")
)

// Handler returns the mux with the same paths as the old terminal.
func (s *printServer) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/print", s.withAuth(s.handlePrint))
	mux.HandleFunc("GET /api/print/{kode}", s.withAuth(s.handleStatus))
	mux.HandleFunc("GET /healthz", s.handleHealth)
	return mux
}

func (s *printServer) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.PrintServer.APIKey == "" {
			s.writeError(w, printErr(http.StatusServiceUnavailable, "PRINT_NOT_CONFIGURED", "print_server.api_key is not set"))
			return
		}
		supplied := r.Header.Get(printAPIKeyHeader)
		if subtle.ConstantTimeCompare([]byte(supplied), []byte(s.cfg.PrintServer.APIKey)) != 1 {
			s.writeError(w, errPrintUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *printServer) handlePrint(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, printMaxBodyBytes)
	var req printRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		s.writeError(w, printErr(http.StatusBadRequest, "INVALID_REQUEST", "invalid JSON body: %v", err))
		return
	}

	code := strings.TrimSpace(req.Kode)
	if code == "" {
		s.writeError(w, printErr(http.StatusBadRequest, "INVALID_REQUEST", "kode is required"))
		return
	}
	if len(code) > 50 {
		s.writeError(w, printErr(http.StatusBadRequest, "INVALID_REQUEST", "kode is too long (max 50 characters)"))
		return
	}
	if req.Queue != nil && strings.TrimSpace(req.Queue.Queue.Kode) != "" {
		code = strings.TrimSpace(req.Queue.Queue.Kode)
	}

	// Keep the queue for `GET /api/print/{kode}` before printing: a status
	// probe right after a print must already see the data.
	if req.Queue != nil {
		s.mu.Lock()
		s.lastQueue[code] = req.Queue
		s.mu.Unlock()
	}

	if err := s.printCard(code, req); err != nil {
		s.writeError(w, err)
		return
	}

	now := s.now()
	s.log.Event("print server: kode=%s force=%t remote=%s", code, req.Force, r.RemoteAddr)
	writePrintJSON(w, http.StatusOK, printResult{
		Kode:        code,
		UnitID:      "Pendaftaran",
		Tanggal:     now.Format("2006-01-02"),
		Printer:     "tercetak",
		RowsChanged: 1,
		Force:       req.Force,
	})
}

// printCard renders and prints one card. The duplicate guard is in memory:
// one kiosk process owns one printer, so a per-day set of printed codes is
// enough to answer the second request with ALREADY_PRINTED. `force` skips the
// guard for a deliberate reprint, exactly like the old terminal.
func (s *printServer) printCard(code string, req printRequest) error {
	if s.prn == nil {
		return errPrintNotConfigured
	}
	if req.Queue == nil {
		return errPrintNoQueue
	}

	s.mu.Lock()
	if s.printed[code] && !req.Force {
		s.mu.Unlock()
		return printErr(http.StatusConflict, "ALREADY_PRINTED", "queue %s has already been printed", code)
	}
	s.mu.Unlock()

	card := cardFromQueue(req.Queue, s.cfg, s.now())
	job := encodeCardJob(card, s.opts, s.job)
	if err := s.prn.Print(job, s.cfg.Print.printCopies()); err != nil {
		s.log.Error("print server: cetak kode=%s gagal: %v", code, err)
		return printErr(http.StatusBadGateway, "PRINT_FAILED", "printer refused the job: %v", err)
	}

	s.mu.Lock()
	s.printed[code] = true
	s.mu.Unlock()
	return nil
}

func (s *printServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.PathValue("kode"))
	if code == "" {
		s.writeError(w, printErr(http.StatusBadRequest, "INVALID_REQUEST", "kode is required"))
		return
	}

	s.mu.Lock()
	printed := s.printed[code]
	q := s.lastQueue[code]
	s.mu.Unlock()

	// An unknown code is a 404, not a fake "menunggu": the registry only
	// holds what this kiosk printed since its last start, so anything else
	// was never seen here. Same shape as the old terminal.
	if q == nil && !printed {
		s.writeError(w, printErr(http.StatusNotFound, "QUEUE_NOT_FOUND",
			"queue %s was not printed by this kiosk today", code))
		return
	}

	printerState := "menunggu"
	if printed {
		printerState = "tercetak"
	}
	birthValid := false
	if q != nil && q.Patient != nil {
		birthValid = strings.TrimSpace(q.Patient.TanggalLahir) != ""
	}
	writePrintJSON(w, http.StatusOK, statusResult{
		Kode:           code,
		UnitID:         "Pendaftaran",
		Tanggal:        s.now().Format("2006-01-02"),
		Printer:        printerState,
		BirthDateValid: birthValid,
	})
}

func (s *printServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	writePrintJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"db":     "ok",
		"time":   s.now().Format(time.RFC3339),
	})
}

func (s *printServer) writeError(w http.ResponseWriter, err error) {
	var perr *printError
	if !errors.As(err, &perr) {
		perr = printErr(http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error")
	}
	writePrintJSON(w, perr.Status, map[string]any{
		"error": map[string]any{"code": perr.Code, "message": perr.Message},
	})
}

func writePrintJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// runPrintServer serves until the process ends. A failure to bind is fatal to
// the kiosk too: staff would otherwise think printing works when the client
// cannot reach it.
func runPrintServer(srv *printServer, addr string, lg *Logger) error {
	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	lg.Event("print server aktif di %s", addr)
	err := httpSrv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
