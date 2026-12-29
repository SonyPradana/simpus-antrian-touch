# simpus-antrian-interactive

Registration queue kiosk for patients, written with **MyGo native**
(`github.com/egoist/mygo`, Go). No webview and no web bundle: every screen is
drawn by MyGo from Go code.

This application only calls the APM facade `simpus-antrian-server`
(`/api/v1/apm/*`). When a printer is configured, every issued number is printed
as a two-sheet queue card: one sheet for the patient, one for staff.

## Running

```powershell
cd touch
$env:GOPROXY="https://goproxy.io,direct"   # proxy.golang.org is unreachable on this machine
go tool mygo dev                            # kiosk window, hot reload
```

Other commands:

```powershell
go test ./...          # screen flow + configuration tests (no network)
go vet ./...
go tool mygo vet .     # MyGo-specific lifetime/goroutine check
go tool mygo build     # release to build/
```

## Configuration

`config.json` is looked up in this order:

1. `CONFIG_FILE`, if the environment variable is set. The file **must** exist;
   a wrong path is reported with the path spelled out.
2. Next to the executable — the normal case for a portable copy.
3. The working folder, so `go run` and `go tool mygo dev` also work.

Nothing about the first option changes the other two: a local `config.json`
beside the exe keeps working exactly as before.

```powershell
Copy-Item config.example.json config.json
```

| Field | Meaning |
|---|---|
| `server_url` | address of `simpus-antrian-server`, default `http://localhost:8080` |
| `api_key` | the server's `APM_API_KEY` value (header `x-api-key`) |
| `poscheck_id` | poscheck id; the server fetches the name of its location |
| `petugas_id` | id of the registration staff member recorded in `visits` |
| `theme` | screen palette: `lotus-terang` (default, bright Lotus) or `lotus` (previous look). Empty or unknown values fall back to the default |
| `mock` | `true` uses invented data in memory, without a server |
| `dry_run` | `true` = the server computes the number without writing to the database. The example file ships with `true` so a fresh install never writes; set it to `false` once the kiosk is ready to issue real queue numbers |
| `windowed` | `true` = a normal window that can be closed. Development only |
| `ticket_reset_seconds` | seconds before the queue number screen returns to the start by itself. Default 10; values below 5 are raised to 5; empty, zero, negative, or non-numeric values use the default |
| `print.printer_name` | exact Windows printer name. Empty = printing off, which is the default |
| `print.puskesmas` | local puskesmas name printed at the top of every card, for example `UPTD PUSKESMAS LEREP`. Server data is never used here |
| `print.faskes` | legacy name for `print.puskesmas`, kept so an older `config.json` keeps its header |
| `print.width_dots` | printable width in dots, matching the head. Default and this kiosk: `384` |
| `print.copies` | number of two-sheet sets. Default 1 |
| `print.feed_lines` | legacy bottom feed in lines, 1-8. Used only when `feed_dots` is 0 |
| `print.feed_dots` | exact bottom feed in dots before a cut. `16` = 2 mm at 203 dpi. Overrides `feed_lines` |
| `print.backfeed_dots` | reverse-feed dots before a sheet, 0-255. Default **0** (off) and the chosen value for this unit: the 17 mm head-to-cutter gap is fixed by the printer. Only for printers that support reverse feed |
| `print.cut_mode` | `each` (default) cuts after every sheet; `end` cuts once after the staff sheet |
| `print.show_lokasi` | `true` prints the `LOKASI` row. Default `false`: the row is hidden but the value is still read, so it can be switched back on without a rebuild |
| `print_server.addr` | listen address of the print API, for example `:8081`. Empty = print server off, which is the default |
| `print_server.api_key` | secret clients send as `X-API-Key`. Required when `addr` is set; an empty key refuses to start the server |
| `autostart` | `true` = the kiosk adds itself to the Windows Run key so it opens after a reboot. Default `false` |

`config.example.json` ships with `dry_run: true`. This is deliberate: copying
the example, filling in `api_key` and `poscheck_id`, and starting the kiosk
will show real patients, real polyclinics, and real queue numbers **without
creating a visit**. Confirm the whole screen flow against the live server
first, then set `dry_run: false` so patients get a number that is recorded in
SIMPUS.

Leaving `dry_run: true` is safe but useless in production: patients receive a
number that the polyclinic never sees.

`config.json` and `log/` are not committed because they contain the API key.
`build/`, `preview/`, and `log/` are generated output and are listed in
`.gitignore`, so they stay out of commits on their own. Keep `config.json` out
of the repo as well.

When `mock: false`, `api_key` and `poscheck_id` must be filled in; the app
refuses to start with a message naming which field is empty. If the file was
not found at all, the message also says which path it looked in.

Logs go to `log/` **next to the executable**, never to the working directory,
so a shortcut or a scheduled task cannot scatter them somewhere else.

### Keeping config outside the app folder

Useful on more than one kiosk, and when the app folder must be replaceable
without losing the key. Once, as Administrator:

```powershell
New-Item -ItemType Directory -Force 'C:\ProgramData\simpus-antrian'
Copy-Item 'C:\simpus-antrian\config.example.json' 'C:\ProgramData\simpus-antrian\config.json'
notepad 'C:\ProgramData\simpus-antrian\config.json'

icacls 'C:\ProgramData\simpus-antrian' /inheritance:r `
  /grant:r 'BUILTIN\Administrators:(OI)(CI)F' 'BUILTIN\Users:(OI)(CI)RX'

[Environment]::SetEnvironmentVariable(
  'CONFIG_FILE', 'C:\ProgramData\simpus-antrian\config.json', 'Machine')
```

The variable only reaches **new** processes: log off and on, or reboot, before
trusting it. Open a fresh terminal and check `$env:CONFIG_FILE` before copying
a shortcut into Startup.

Without Administrator rights, the same thing per user:

```powershell
$dir = "$env:LOCALAPPDATA\simpus-antrian"
New-Item -ItemType Directory -Force $dir
Copy-Item 'C:\simpus-antrian\config.example.json' "$dir\config.json"
[Environment]::SetEnvironmentVariable('CONFIG_FILE', "$dir\config.json", 'User')
```

That kiosk must then run as the same Windows user that set the variable.

## Queue card printer

Printing is off until `print.printer_name` names a printer; an empty name is
how it is switched off, so there is no separate switch to fall out of step.
When set, every issued number prints **two sheets in one job**: the patient
sheet, a cut, the staff sheet, a cut.

```json
"print": {
  "printer_name": "POS-80C",
  "puskesmas": "Puskesmas Lerep",
  "faskes": "",
  "width_dots": 384,
  "copies": 1,
  "feed_lines": 1,
  "feed_dots": 16,
  "backfeed_dots": 0,
  "cut_mode": "each",
  "show_lokasi": false
}
```

`print.puskesmas` is the header key. The card prints it exactly as written, so
`Puskesmas Lerep` stays mixed case; only the empty fallback is `PUSKESMAS`.
`print.faskes` is the old name and is still read when `print.puskesmas` is
empty. The Petugas menu and the start-up log both show the header that was
actually loaded, together with the config path, so a wrong `config.json` is
visible without a test print.

The card is rendered to a 1-bit bitmap and sent as an ESC/POS raster image, not
as native printer text. That is what makes the Archivo Black number, IBM Plex
Sans body, dotted rules, black bands and the scissors cut line
match the design. The fonts are embedded in the exe under the SIL Open Font
License; there is no font install step on the kiosk. The OFL texts live in
`assets/fonts/` and are included in the portable zip.

`width_dots` is the printable width of the head in dots. Keep the value that
already prints correctly on the unit: this kiosk uses **384**, so the card is
48 mm of the 80 mm paper. Do not raise it to 576 unless the printer really has
a 576-dot head and the paper is aligned for it; a too-wide value is not centred
and can clip the right edge. The design canvas adds 28 dots of margin on each
side, but those margins are cropped before the raster is sent, because the
print head cannot put ink there.

The layout is chosen automatically from the queue response, not from a config
switch:

- **detail**: an existing patient with a name. It keeps the DATA PASIEN block
  with name, address, birth date, age, RM number and guarantee, and prints the
  time down to the second (`08.14.32`). The address sits on the left; `NO. RM`
  shares the narrow right column with `USIA`, so the two line up. The address
  stays on one line by shrinking its font to 20 dots and only wraps to a second
  line when it is still too wide, which on 58 mm paper means a genuinely long
  address. A BPJS-inactive fallback also uses the detail layout: the queue
  itself is `mode=blank`, but the paper keeps the identity saved from the
  lookup so the counter can match the patient to the new number.
- **compact**: a new patient, a blank queue, a fallback without patient data,
  or an incomplete result. It stops before DATA PASIEN and prints only the
  queue details and time to the minute (`08.14`). There is no blank patient
  form on the card; identity is completed at the counter.

Each field on the card comes from one place:

| Row | Source |
|---|---|
| header | `print.puskesmas`, then the legacy `print.faskes`, then `PUSKESMAS` |
| `LOKASI` | `lokasi` from the server (`poschecks.nama`: Puskesmas Induk, PKD, PUSTU), then `poscheck_id`. Hidden unless `print.show_lokasi` is `true` |
| `ALAMAT` | `patient.alamat`, the domicile address in SIMPUS (detail card only) |
| `NO. RM` | `patient.no_rm`, digits only: `0012345`, not `00-12-345` |
| `JAMINAN` | `patient.jenis_pasien` from SIMPUS, trimmed and uppercased for readability. SIMPUS may send any patient type, for example `UMUM`, `BPJS PBI`, `BPJS NON PBI`, `UMUM - LUAR WILAYAH`, `BPJS PBI FASKES LUAR`, or `BPJS NON PBI FASKES LUAR`. An empty value prints `UMUM`; a verified inactive BPJS card adds `(NONAKTIF)`. On a BPJS-inactive fallback the saved identity is printed with the SIMPUS label and `(NONAKTIF)` |

The header is local deployment data. `bpjs.nama_provider` is the faskes that
issued the BPJS card, not this puskesmas, so it is never used as the header.

## Paper margins

Two different margins are in play, and only one of them belongs to the app:

- **Top blank after a cut** is the physical distance from the print head to the
  cutter blade: **17 mm** on this POS-80C. Comparing it with another legacy
  print application showed the same margin, so it is a printer limit, not a
  renderer bug. `print.backfeed_dots: 120` shaved it slightly, but the chosen
  setting is **0**: no `ESC K`, no reverse-feed risk, margin stays at 17 mm.
  The only real lever for the top gap is the printer utility's **Advanced
  Settings → Reduction Of Excessive Top Margin** (and *Bottom Margin*). If the
  clone has no such setting, the gap cannot be removed from software.
- **Bottom blank before a cut** is what the app feeds, and it is separate from
  the hardware gap. The printed card is **791 dots = 98.9 mm**, and **101 mm to
  the last row is the target, 104 mm the hard maximum**. `print.feed_dots: 16`
  adds 2 mm, so the printed card path is about **100.9 mm**, inside the budget.
  `print.feed_lines` is only the legacy fallback when `feed_dots` is 0. If the
  cutter clips the last row, raise `feed_dots` by 8 at a time but keep the
  raster plus feed at or below 832 dots (104 mm). The 17 mm hardware margin sits
  outside that 101–104 mm printed-card budget, so total paper consumption is
  about 118 mm per card.

The sample card used by **Tes cetak** no longer adds the extra
`INI TES, BUKAN NOMOR ANTRIAN` band; `CONTOH - TES CETAK` is enough. It is now
the same 791-dot height as a real detail card, so a test print exercises the
same paper length as production.

Because the top gap comes from the hardware, a test print is the only way to
check it: measure the blank above the card before changing `backfeed_dots`.
The gap is not a layout or config error, so a rebuild cannot remove it.

`print.cut_mode: "end"` cuts once after the staff sheet instead of twice. That
removes the top margin of the second sheet and saves one feed, at the cost of
tearing the two sheets apart by hand.

`SERVER_PROMPT.md` used to hold a follow-up request for `simpus-antrian-server`.
That request is now answered by the server itself: `patient.alamat`,
`patient.jenis_pasien`, and `lokasi` are already in the queue response.
`simpus-antrian-client` forwards the same fields through `buildPrintQueue`, so
cards printed through the web client use the SIMPUS guarantee as well.

Install the printer in Windows first, the way the vendor instructs, then copy
its name exactly — a typo is the most common failure:

```powershell
Get-Printer | Select-Object Name, DriverName
```

Printing is **best effort**. The number is already on screen and in SIMPUS, so
a printer that is off, unplugged, or out of paper never blocks the patient and
never shows a message: the failure only goes to `log/` and the kiosk keeps
issuing numbers. That silence is why the Petugas menu has **Tes cetak**: it
sends the two-sheet sample and reports the result in the dialog, which is the
only place a broken printer becomes visible before a patient finds it.

`dry_run: true` cards print too, marked **MODE UJI** and **TIDAK TERSIMPAN DI
SIMPUS**, so the printer can be checked against the real server without
creating a visit.

The old `printer` object (`printer.name`, `printer.copies`) is still read as a
fallback, so an existing `config.json` keeps printing after an update.

## Print server

The kiosk is also the print server. `simpus-antrian-client` used to call
`simpus-antrian-terminal`, which only wrote a `printer='medium'` flag to MySQL
and left the printing to the legacy print server. That database and that flag
are gone: the client sends the full queue result it already holds from the APM
response, the card is rendered by the same renderer the kiosk uses, and the
bytes go straight to the thermal printer.

```json
"print_server": {
  "addr": ":8081",
  "api_key": "print-secret"
}
```

An empty `addr` is off, the same convention as an empty `printer_name`. A set
`addr` with an empty `api_key` refuses to start the kiosk: the operator must
not discover the missing key from a client's 401.

| Method | Path | Auth | Purpose |
|---|---|---|---|
| `POST` | `/api/print` | Yes | Render and print the card for one queue code |
| `GET` | `/api/print/{kode}` | Yes | Check the print state of a code |
| `GET` | `/healthz` | No | Process check; `db` is always `ok` because there is no database |

`POST /api/print` keeps the old terminal contract plus one field:

```json
{
  "kode": "A001",
  "force": false,
  "queue": { "mode": "registration", "patient": { "nama": "..." }, "poli": { "nama": "..." }, "antrian": { "kode": "A001" } }
}
```

`queue` is the APM queue result the client received from
`POST /api/v1/apm/queue`. Without it the server answers
`422 QUEUE_DATA_MISSING`: a compact card from a bare code would drop the
patient name, so the client is asked to send what it already holds. `kode`
follows `queue.antrian.kode` when both are present.

Responses and errors use the same shapes as the old terminal, so the client's
error handling is unchanged:

| HTTP | `error.code` | Cause |
|---|---|---|
| `400` | `INVALID_REQUEST` | Invalid JSON, unknown field, or empty `kode` |
| `401` | `UNAUTHORIZED` | `X-API-Key` is missing or invalid |
| `404` | `QUEUE_NOT_FOUND` | `GET /api/print/{kode}` for a code never printed today |
| `409` | `ALREADY_PRINTED` | The code was printed by this kiosk today; `force: true` skips it |
| `422` | `QUEUE_DATA_MISSING` | No `queue` in the body |
| `502` | `PRINT_FAILED` | The printer refused the job |
| `503` | `PRINT_NOT_CONFIGURED` | No printer configured, or `api_key` empty |

The full contract lives in [`docs/api.md`](docs/api.md). The client depends on
that document only, so a future print relay can replace the direct connection
without a client change.

The duplicate guard is in memory: one kiosk process owns one printer, so a
per-day set of printed codes answers the second request with
`ALREADY_PRINTED`. Restarting the kiosk clears it — the same restart that
clears the printer's own idea of what was printed.

The client points at this server with:

```dotenv
PRINT_API_BASE_URL=http://<ip-kiosk>:8081
PRINT_API_KEY=print-secret
```

`/healthz` answers `db: "ok"` unconditionally. The field means "no database
dependency", which is what the client's readiness check needs to see.

### Testing without a printer

`preview` renders the real bitmap without opening the kiosk window and writes
PNG plus PDF:

```powershell
go run . preview -out preview
```

It produces both variants, both sheets, a blank compact card, the BPJS-inactive
fallback card and the sample card. The PDF pages are 58 mm wide at the default 384 dots, with the raster
centred exactly where the thermal printer would put it. Print the PDF at
**100% / Actual size**, not “Fit to page”, if the paper check needs to match
the real width. PNG files are 440 px wide including the 28-dot design margins
and are the easiest way to review spacing.

`preview` flags: `-variant detail|compact|all`, `-width`, `-faskes`, `-lokasi`.
`-faskes` sets the header name, same as `print.puskesmas`. `-lokasi` is empty by
default, matching `show_lokasi: false`; pass a name to review the row as it
would print. The flag only forces a layout for review; the kiosk chooses the
layout automatically. `preview/` is generated output; do not commit it.

Preview at the width configured for the unit. This kiosk uses the default 384:

```powershell
go run . preview -out preview -width 384
```

No printer on the dev PC? Any installed printer proves the plumbing, and
**Send To OneNote 16** is handy when it exists: its port is `nul:`, so the job
succeeds and nothing is printed.

```json
"print": { "printer_name": "Send To OneNote 16" }
```

## Autostart after a power cut

A kiosk that needs somebody to click an icon after an outage is not a kiosk.
Set `"autostart": true` and the app puts its own path in the Windows Run key
(`HKCU\Software\Microsoft\Windows\CurrentVersion\Run`, value
`SimpusAntrianKiosk`). No Administrator rights, no service, no installer.

The entry is **reconciled on every start**, not written once:

| `autostart` | What the next start does |
|---|---|
| `true` | writes or repairs the entry so it points at the exe running now |
| `false` or missing | removes the entry |

That is what makes moving the app folder safe: unpack a new zip somewhere else,
start it once, and the old path is replaced. Turning autostart off is the same
one-line change.

Two guards:

- A binary running from the temp folder is **never** registered. `go run` and
  `go tool mygo dev` build into temp, and Windows would then try to start a file
  that no longer exists. The skip is written to `log/`.
- A registry that refuses to be written never stops the kiosk. It is an `ERROR`
  line in `log/`, and the kiosk opens as usual.

### Autostart is not auto-login

This is the part that surprises people. If the PC stops at the Windows login
screen after an outage, **nothing starts**, autostart or not: Windows runs the
Run key only after somebody logs in.

To bring the kiosk back with nobody present, the PC must log in by itself:

```powershell
netplwiz
```

Clear "Users must enter a user name and password", then enter the kiosk
account's password once. That stores the password in the machine's credential
store, so treat it as a physical-security decision for the site: anyone who
reaches the PC gets that session. If that is not acceptable, keep the kiosk
behind a locked door and accept that a power cut needs a person.

Check the entry without opening the app:

```powershell
Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name SimpusAntrianKiosk
```

## Screen flow

| Screen | Content | Action |
|---|---|---|
| 1. Start | two buttons: has identity / new patient | goes to screen 2 or straight to screen 4 (`mode=blank`) |
| 2. Identity | one box: RM number / NIK / BPJS number + numeric keyboard in phone layout (1-2-3 on top, 0 at the bottom). Enter in the box searches | `POST /apm/lookup` (`pcare=false`) |
| 3. Confirmation | name, RM no., birth date, age, address, guarantee from SIMPUS | "Bukan Saya" goes back, or continue |
| 4. Polyclinic | two-column grid of active polyclinics, each with a cluster icon | `GET /apm/poli` |
| 5. Doctor | today's doctors + practice hours + remaining quota | `GET /apm/dokter?poli_id=` |
| 6. Summary | all choices + guarantee | `POST /apm/queue`; a BPJS-inactive answer stays on this screen for two attempts, then the next press takes a blank/new number |
| 7. Number | large queue code, polyclinic, doctor, remaining queue | "Selesai" below the number returns to screen 1; also returns automatically after `ticket_reset_seconds` (default 10) |

Rules that bind the code:

- **The patient does not pick the identity type.** One box, three types; the
  length of the number decides (`ParseIdentifier` in `ident.go`):

  | Length | Read as | Sent as |
  |---|---|---|
  | 1–6 | RM number, left-padded with zeros | `no_rm` |
  | 13 | BPJS number | `no_bpjs` |
  | 16 | NIK | `nik` |
  | 7–12, 14, 15, 17+ | **not supported yet** | — (Cari button disabled) |

  The box accepts digits only: spaces, dots, and hyphens are stripped, so a
  number pasted from WhatsApp comes in clean. The box is an ordinary text
  input, so `Ctrl+V` (paste) and `Ctrl+C` (copy) work without extra buttons.
  It has focus when the screen opens, and Enter searches when the length is
  valid — the same rule as the Cari button.
- **Batal** sits at the far left of the same bottom action bar on every flow
  screen. One tap returns to the start and discards the half-finished session;
  **Kembali** is beside it and keeps the identity so one wrong digit can be
  fixed without starting over.
- **Cluster icons are display-only.** The polyclinic screen matches the
  server's service name (`klaster 3`, `ibu`, `anak`, `remaja`, `gigi`, `pkg`)
  to one embedded line icon; an unknown name gets a neutral icon. The icon
  never changes the poli ID, order, or the request sent. Each card shows the
  full server name, so no separate legend is needed.
- Queue mode is never guessed: `ModeForLookup` (`api.go`) translates the
  server's lookup table. `existing_active` → `registration`,
  `existing_inactive`/`new` → `blank`, `existing_bpjs_unknown` → follows
  `can_register`.
- `mode=blank` does **not** send an identity or `petugas_id`; the server
  rejects it with `400 INVALID_INPUT`.
- `pcare=true` at registration so that "Nama Faskes" is filled in SIMPUS.
- **BPJS inactive at the queue step.** When `POST /apm/queue` returns
  `BPJS_INACTIVE` for an existing patient, the kiosk stays on the summary and
  shows the existing error. The patient can press the same button again or
  press Batal. After two such answers, the next press takes `mode=blank` with
  the same poli, doctor and poscheck, without identity or `petugas_id`. The
  system queue is new/blank; the paper keeps the identity saved from the
  lookup, prints the SIMPUS guarantee with `(NONAKTIF)`, and adds the footer
  note `NOMOR BARU - DAFTAR DI LOKET`. The saved patient data lives in memory
  for that session only.
- `ALREADY_REGISTERED` (409) is not a failure: the number from
  `data.antrian.kode` is still shown with the note "sudah terdaftar".
- `QUEUE_BUSY` is retried after 1s, then 2s, before giving up.

## Kiosk mode

The app is locked down by default for mounting at the registration desk: full
screen, always on top, no close/minimize/maximize buttons, cannot be resized
or dragged, and does not appear in the taskbar. The window uses a normal
Windows frame (not frameless) so that full screen can be entered and left
without breaking position and size. The window is created with
`kioskOptions` (`kiosk.go`) from `mygo.WindowOptions`.

During development, set `"windowed": true` in `config.json` so the window can
be resized and closed like an ordinary app. The `kiosk_test.go` test makes
sure each lock cannot disappear by accident.

### Switching to a normal window without exiting

The Petugas dialog has one button whose label follows the current mode:
**"Pakai jendela biasa"** in full screen, **"Kembali ke layar penuh"** when
already in windowed mode. Useful when staff need to open another application
without shutting down the kiosk.

The normal window produced by this button is a standard Windows window: it has
a title bar, can be dragged, resized, minimized, and maximized. The X button
does **not** close the app (`OnClose` refuses); closing still goes through the
"Keluar" button in the same dialog, so the event is recorded in the log.

The mode is not persisted across restarts: every time it runs, the kiosk goes
back to full screen.

### Leaving the kiosk (staff)

The small **Petugas** button in the bottom-right corner of the footer opens the
**Menu Petugas**. If a keyboard is present, `Ctrl` + `Alt` + `Q` does the same
thing. Inside there is a display option, then a "Keluar" button with
confirmation.

The button is deliberately small and dimly coloured so patients do not take it
for part of the flow, yet it stays visible — the kiosk must always have an exit
that a person can find.

> History: the first version used a 5-tap gesture on an invisible 56×56 box in
> the corner. That failed in real testing — staff could not find it. When the
> box was enlarged to 140×140, it instead covered the "Ya, Ini Saya" button.
> A visible button is the right choice. Right-click / long-press were rejected
> too: on Windows touch screens a long press becomes a right-click, and nobody
> looks for a right-click on a kiosk with no context menu.

While the dialog is open, the 120-second timer stops — staff are not thrown
back to the start screen while working.

## Timer

Every screen except screen 1 returns to the start after **120 seconds** without
touch. A countdown warning appears in the last 20 seconds. The timer uses the
frame clock (`c.Now()` + `c.After`), not `time.Now()`, so tests can advance time
with `tt.Advance`.

## Structure

| File | Content |
|---|---|
| `main.go` | kiosk state, screen actions, timer, `main()`, preview branch |
| `view.go` | 7 screens, all functions of state |
| `ident.go` | identity auto-detection rules (`ParseIdentifier`, `CleanIdentifier`) |
| `kiosk.go` | `kioskOptions` + `windowLockFor`/`applyWindowMode` (window locks and display mode) |
| `api.go` | APM HTTP client + contract types + `ModeForLookup`/`VerdictOf` |
| `mock.go` | invented data for `mock: true` |
| `config.go` | `config.json` and its validation |
| `card.go` | card data mapping, date/time/age/RM/guarantee formatting |
| `render.go` | 1-bit card layout, embedded fonts, boxes/rules/scissors |
| `raster.go` | ESC/POS `GS v 0` encoder and two-sheet job |
| `printserver.go` | print API served to `simpus-antrian-client`: render + print, no database |
| `preview.go` | `preview` command: PNG output without a printer |
| `pdf.go` | minimal paper-width PDF writer for print testing |
| `log.go` | daily log `log/kiosk-YYYY-MM-DD.log` |
| `theme.go` | theme registry: bright Lotus (default) + previous Lotus, 7:1 contrast test |
| `icons.go` | embedded cluster icons + name-to-icon mapping (`poliIcon`) |
| `keypad.go` | on-screen numeric keyboard in phone layout |
| `assets/fonts/` | Archivo Black + IBM Plex Sans TTF and their OFL license texts, embedded at build time |
| `assets/icons/` | line icons for Klaster 2, Klaster 3, Lintas Klaster, PKG, and the neutral fallback, embedded at build time |

Network data never touches state from another goroutine: results are installed
through `Window.Update`, and answers that arrive after the patient has left are
discarded via the `gen` marker.

## Testing against the real server

Ordinary tests (`go test ./...`) use mocks and need no network. The
`contract_test.go` tests only run with `APM_LIVE=1` and a `config.json`
containing `mock: false` + a real API key:

```powershell
.\antrian.exe serve -addr :8080   # from the simpus-antrian-server repo
cd ..\touch
cmd /c "set ""APM_LIVE=1"" && go test -run TestLive -v ."
```

The four tests that run:

| Test | What it checks | Writes to DB? |
|---|---|---|
| `TestLiveContract` | shape of `options`, `poli`, `dokter`, `lookup`, queue `dry_run` | no |
| `TestLiveUI` | the 7 screens run with real data, stopping at the summary | no |
| `TestLiveQueueBody` | the kiosk's own `queueBody()` body is accepted by the server, `dry_run` | no |
| `TestLiveRegistrationBody` | the `mode=registration` fields are read (an invented number is answered with `PATIENT_NOT_FOUND`) | no |

No test presses "Ambil Nomor Antrian", so no queue row is actually issued. When
done, return `config.json` to `mock: true`.

`QUOTA_EXCEEDED` on a particular polyclinic is a legitimate business error (the
doctor's quota is used up), not a contract bug — that is why the tests try the
polyclinics one at a time.

## Running against the real server (build)

`go tool mygo build` produces `build/windows-amd64/simpus-antrian-interactive.exe`.
Copy `config.json` next to the exe — the kiosk reads it from the exe folder
first, or point `CONFIG_FILE` at it.

```powershell
cd touch
go tool mygo build
Copy-Item config.json build\windows-amd64\config.json
.\build\windows-amd64\simpus-antrian-interactive.exe
```

`--out` can send the build somewhere else, and `CONFIG_FILE` can point at the
config instead of copying it.

`dry_run` **must** be `true` during testing. That way the queue number is
computed by the server from real data, but no row is written to the database and
the number screen shows the **MODE UJI** warning. Set `"dry_run": false` only
once the kiosk is at the registration desk and its numbers should be recorded
in SIMPUS.

## Releases and CI

`.github/workflows/ci.yml` runs on every push to `main` and every pull request:
`gofmt -l .`, `go vet ./...`, `go tool mygo vet .`, `go tool mygo build`, and
`go test ./...`. Everything runs on `windows-latest` because MyGo draws Win32
windows through purego; there is no portable build. The four `TestLive*` tests
skip themselves without `APM_LIVE=1`, so CI needs no API key.

`.github/workflows/release.yml` runs when a `v*` tag is pushed. It refuses to
publish if the tag does not match `version` in `mygo.json`, then attaches:

| Asset | Contents |
|---|---|
| `simpus-antrian-interactive-<version>-windows-amd64.zip` | exe, `config.example.json`, `README.md`, `LICENSE`, `OFL-*.txt` |
| `simpus-antrian-interactive-setup-<version>-amd64.exe` | installer |
| `SHA256SUMS.txt` | checksums for both |

The zip is the recommended download. It is the only asset that runs on its
own: unpack it, copy `config.example.json` to `config.json`, fill in the key,
and start the exe. A bare exe is never published, because without a
`config.json` beside it the kiosk refuses to start.

Verify a download before copying it to a kiosk:

```powershell
Get-FileHash .\simpus-antrian-interactive-0.4.1-windows-amd64.zip -Algorithm SHA256
```

```powershell
git tag v0.4.1
git push origin v0.4.1
```

Bump `version` in `mygo.json` before tagging; the zip and installer names come
from that field.

## License

MIT — see `LICENSE`. Copyright (c) 2026 SonyPradana.