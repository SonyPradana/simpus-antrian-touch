package main

// Card printing is best effort by design. A kiosk at the registration desk
// must keep issuing numbers when the paper runs out, the printer is unplugged,
// or the spooler is down: the number is already on screen and in SIMPUS. Every
// failure is logged, never shown to the patient and never retried in a loop
// that could block the queue.

// printer is the one thing the kiosk needs from a printer. Narrow on purpose:
// tests use a fake, and the USB/RAW details stay in one place.
type printer interface {
	// Print writes one complete job. Returning an error means "no paper came
	// out", which the caller logs and ignores.
	Print(job []byte, copies int) error
	// String is the printer name, shown in the staff menu so staff can see
	// which printer is configured without opening config.json.
	String() string
}
