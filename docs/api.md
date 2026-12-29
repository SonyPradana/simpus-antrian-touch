# Print API contract — kiosk print server

The kiosk (`simpus-antrian-touch`) serves this API so `simpus-antrian-client`
can print queue cards. It replaces `simpus-antrian-terminal`: same paths, same
error shape, no database. The client sends the full APM queue result it already
holds; the card is rendered by the same renderer the kiosk uses and printed
directly.

This document is the contract. The client depends only on it, not on the
kiosk's internals. A future print relay must implement the same contract, so
the client keeps working by changing `PRINT_API_BASE_URL` alone.

## General

- Base URL: `http://<kiosk>:8081` (`print_server.addr` in the kiosk's
  `config.json`)
- Format: `application/json; charset=utf-8`
- Authentication: `X-API-Key: <print_server.api_key>` on `/api/print` and
  `/api/print/{kode}`; `/healthz` is unauthenticated
- No CORS: calls come from the BFF, never the browser
- Expected latency: under 2 seconds on the LAN; the client times out at
  `PRINT_TIMEOUT_MS` (default 5000)

## Endpoints

| Method | Path | Auth | Purpose |
|---|---|---|---|
| `POST` | `/api/print` | Yes | Render and print the card for one queue code |
| `GET` | `/api/print/{kode}` | Yes | Check the print state of a code |
| `GET` | `/healthz` | No | Readiness probe for the client's Cetak button |

### `POST /api/print`

Request:

```json
{
  "kode": "A001",
  "force": false,
  "queue": { "mode": "registration", "patient": { "nama": "..." }, "poli": { "nama": "..." }, "antrian": { "kode": "A001" } }
}
```

| Field | Type | Meaning |
|---|---|---|
| `kode` | string, required | Queue code, max 50 characters after trimming |
| `force` | bool, optional | Skip the `ALREADY_PRINTED` guard for a deliberate reprint |
| `queue` | object, required | The APM queue result from `POST /api/v1/apm/queue`, as-is |

`kode` follows `queue.antrian.kode` when both are present. Unknown fields are
rejected with `400 INVALID_REQUEST`.

The card reads these queue fields, so a relay must forward them:

| Field | Used for |
|---|---|
| `patient.nama`, `patient.no_rm`, `patient.tanggal_lahir` | DATA PASIEN block |
| `patient.alamat` | `ALAMAT` row on the detail card |
| `patient.jenis_pasien` | `JAMINAN` row: the SIMPUS patient type, trimmed and printed in uppercase. Examples: `UMUM`, `BPJS PBI`, `BPJS NON PBI`, `UMUM - LUAR WILAYAH`, `BPJS PBI FASKES LUAR`, `BPJS NON PBI FASKES LUAR`. An empty value becomes `UMUM` |
| `bpjs.aktif` | `(NONAKTIF)` note added to the SIMPUS guarantee when BPJS is verified inactive |
| `antrian.*`, `poli.nama`, `dokter.nama_dokter` | queue number, room, doctor, clock |
| `lokasi` | `LOKASI` row (`poschecks.nama`); only drawn when the kiosk sets `print.show_lokasi: true` |

The puskesmas name at the top of the card is **not** part of this payload; it
comes from the kiosk's `print.puskesmas`. `bpjs.nama_provider` is the BPJS
faskes and is deliberately not printed.

Response `200 OK`:

```json
{
  "kode": "A001",
  "unit_id": "Pendaftaran",
  "tanggal": "2026-12-02",
  "printer": "tercetak",
  "rows_terubah": 1
}
```

`rows_terubah` is always `1` on success: the job reached the printer, which is
what the old terminal's flag promised. `force: true` is echoed back when set.

### `GET /api/print/{kode}`

Response `200 OK` for a code this kiosk has seen today:

```json
{
  "kode": "A001",
  "unit_id": "Pendaftaran",
  "tanggal": "2026-12-02",
  "printer": "tercetak",
  "tgl_lahir_valid": true
}
```

`printer` is `tercetak` or `menunggu`. `tgl_lahir_valid` says whether the
patient's birth date was present in the queue data.

`404 QUEUE_NOT_FOUND` for a code this kiosk has not seen since its last start.
The registry is in memory: restarting the kiosk clears it, so a code printed
yesterday is unknown, not "menunggu".

### `GET /healthz`

`200 OK`:

```json
{
  "status": "ok",
  "db": "ok",
  "time": "2026-12-02T08:14:32+07:00"
}
```

`db` is always `"ok"`: there is no database. The client's readiness check
requires `status === "ok" && db === "ok"`, so the field reports the absence of
a database dependency. A future relay may add fields (for example
`devices: [...]`); unknown fields are ignored by the client.

## Errors

All errors use this shape:

```json
{
  "error": {
    "code": "ALREADY_PRINTED",
    "message": "queue A001 has already been printed"
  }
}
```

| HTTP | `error.code` | Cause |
|---|---|---|
| `400` | `INVALID_REQUEST` | Invalid JSON, unknown field, or empty/overlong `kode` |
| `401` | `UNAUTHORIZED` | `X-API-Key` is missing or invalid |
| `404` | `QUEUE_NOT_FOUND` | `GET /api/print/{kode}` for a code never printed by this kiosk today |
| `409` | `ALREADY_PRINTED` | The code was printed by this kiosk today; `force: true` skips it |
| `422` | `QUEUE_DATA_MISSING` | No `queue` in the body; a compact card without patient data is refused |
| `502` | `PRINT_FAILED` | The printer refused the job; the code stays printable |
| `503` | `PRINT_NOT_CONFIGURED` | No printer configured on the kiosk, or `api_key` empty |
| `500` | `INTERNAL_ERROR` | Unexpected failure |

`ALREADY_PRINTED` is an idempotent success from the client's point of view:
the command is already recorded, so the client treats it as `{ ok: true }`.
A failed print (`502`) does not mark the code as printed, so a retry can
succeed.

## Stability and the future relay

- The client depends on this contract only. Changes must be **additive**: new
  optional request fields, new response fields, new error codes. A breaking
  change means a new version (`/api/v2/print`), never a silent change.
- A future print relay (client → server → kiosk) must implement this same
  contract. The only anticipated additions are `503 DEVICE_OFFLINE` when the
  kiosk has not connected to the relay, and optional fields on `/healthz`.
- The client tolerates unknown fields (zod strips them) and unknown error
  codes (generic message), so additive growth needs no client release.
