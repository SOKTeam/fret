# Fret architecture

> v1 of 2026-11-07.

## Overview

Fret is **a single Go binary** that holds everything: the download engine, the API, the SvelteKit
interface (compiled statically and embedded with `embed`) and the CLI.

```text
                ┌──────────────────────────── fret (binary) ─────────────────────────────┐
 Browser ──────▶│ HTTP :8080  ── REST API /api/v1 ── SSE /api/v1/events ── static UI     │
 CLI fret add ─▶│                     │                                                  │
 CnL extension ▶│ HTTP :9666 (collect)│                                                  │
                │                     ▼                                                  │
                │   Service (packages, files, accounts, settings)                        │
                │        │                    ▲ events (internal bus)                    │
                │        ▼                    │                                          │
                │   The dock (scheduler) ───▶ Dock doors (workers)                       │
                │        │                        │                                      │
                │        ▼                        ▼                                      │
                │   Plugins: carriers, forwarders                       HTTP downloader  │
                │                                                  (segments, resume)    │
                │   After delivery: inspection on arrival → unpacking                    │
                │                                                                        │
                │   Storage: SQLite (data/state)    ·    Warehouse: disk (files)         │
                └────────────────────────────────────────────────────────────────────────┘
```

## Technical choices

| Topic | Choice | Why |
| --- | --- | --- |
| Language | Go ≥ 1.27 | Single binary, native concurrency, tiny Docker image |
| HTTP router | `net/http` (Go 1.22 pattern routing) | No dependency, enough for a REST API |
| Real time | **SSE** (Server-Sent Events) | Server → client stream only, native in browsers, automatic reconnection, simpler than WebSocket |
| Database | **SQLite** via `modernc.org/sqlite` (pure Go, no CGO) | Single file, easy backup, painless cross-compilation |
| SQL access | `sqlc` (hand-written SQL → typed Go code) + embedded migrations | No ORM, readable queries |
| Frontend | SvelteKit 3 + Svelte 5, `adapter-static`, TypeScript | Embedded in the binary, `200.html` SPA shell |
| Logs | `log/slog` (text or JSON) | Standard library |
| CLI | `fret serve`, `fret add <url>…`, `fret status` | Same binary; the CLI calls the local API |

## Repository layout

```text
cmd/fret/              entry point (serve, add, status, healthcheck, version)
internal/
  app/                 wiring of the components, lifecycle
  config/              startup configuration (flags + FRET_* variables)
  store/               SQLite: migrations, sqlc queries
  core/                domain model: statuses, state machine, parcel numbers
  queue/               the dock: scheduler, priorities, dock doors, gauge, dock hours, resume, unpacking
  transfer/            HTTP downloader: segments, resume, speed limiting
  plugin/              interfaces, registry, HTTP helpers
    onefichier/        carrier 1fichier
    rapidgator/        carrier Rapidgator (premium account)
    mega/              carrier MEGA (files, folders, decryption while downloading)
    googledrive/       carrier Google Drive (files, folders)
    dropbox/           carrier Dropbox
    mediafire/         carrier MediaFire (files, folders)
    pixeldrain/        carrier Pixeldrain (files, lists)
    wetransfer/        carrier WeTransfer
    plugintest/        fake service for plugin tests
    alldebrid/         forwarder AllDebrid
    realdebrid/        forwarder Real-Debrid
  carriers/            resolution chain (forwarder → premium → free → direct)
  accounts/            encrypted accounts, periodic checks
  clicknload/          collection: Click'n'Load server (:9666)
  unpack/              ZIP / RAR / 7z extraction
  disk/                free and total space of the warehouse disk (per system)
  api/                 REST + SSE handlers, middlewares, serving the UI
  auth/                password (argon2id), sessions, API tokens
  secret/              local key data/secret.key, AES-256-GCM encryption
  events/              internal event bus (pub/sub)
web/                   SvelteKit (build → web/build, embedded)
docs/
```

## Data model

```text
Package (shipment)       1 ─── n   File (parcel)         1 ─── n   Segment
  id, name, folder                   id (FR-0042), url,               index, start, end, received
  priority, password                 name, size, carrier,
  created_at, stored_at              status, error, checksum,
                                     resolved_url, attempts
                                           │
                                           1 ─── n   Event (tracking): timestamp, status, code, message

Account: type (carrier/forwarder), plugin, encrypted credentials, state, quota, expiry
Setting: JSON key/value
```

- The `FR-0042` number is a displayable sequential identifier; the internal key stays an integer.
- The tracking history ("Picked up 14:02 → In transit 14:03…") is stored, not rebuilt.
- `stored_at` is set when the shipment leaves the dock for the warehouse (0 while on the dock);
  `unpacked_items` records the top-level paths each unpacking placed, for "delete the files".
- Account credentials are encrypted at rest with a key generated on first start (`data/secret.key`).

## Lifecycle of a parcel

```text
queued ──▶ resolving ──▶ downloading ──▶ verifying ──▶ extracting ──▶ finished
  ▲ (At the dock) │ (Picked up)  │ (In transit) (Inspection) (Unpacking)  (Delivered)
  │            ├──▶ waiting (Held at customs: wait imposed by the carrier)
  │            └──▶ offline (Return to sender)
  └── retrying (Missed delivery, exponential backoff) ◀── network error / 5xx
      paused (Held) · corrupted (Damaged) · duplicate (Already in the warehouse)
```

Technical statuses are those of `docs/brand/DIRECTION.md`. A state machine in `core` refuses any
unplanned transition.

## The dock (scheduler)

- A single loop takes `queued` parcels by shipment priority (Express > Standard > Overnight), then by the
  shipment's position at the dock, then by order within the shipment.
- **Dock doors**: global number of simultaneous transfers (1 to 20, default 3), plus a limit per carrier
  (e.g. free 1fichier = 1).
- **Dock hours**: weekly windows to close the dock, reduce the gauge or open the night slot. Without any
  night slot, "Overnight" simply leaves after every other shipment.
- **Gauge**: token-bucket limiter (`golang.org/x/time/rate`) shared by all transfers, editable at runtime.
- **Closed dock**: no more departures; parcels in transit go back to `queued`, keeping their progress.
- **Failures**: network, 5xx or 429 → `retrying` (missed delivery) with a delay doubled at each attempt
  (10 s, 20 s, 40 s… capped at 10 min), then `paused` after 5 attempts; 404, 410, 403… → `offline`.
- **Duplicates**: a link already at the dock or delivered, or a name already present (or in transit) in
  the destination folder → `duplicate`. An existing warehouse file is never overwritten.
- **Warehouse**: each shipment has a relative subfolder; file names are cleaned (separators, control
  characters, reserved names), `..` and absolute paths are refused.
- On restart, `resolving`, `waiting` and `downloading` parcels go back to `queued` and resume where they
  were.
- **SSE events**: `package.updated`, `package.removed`, `file.updated`, `file.removed`, `queue.state`,
  `queue.reordered` and `progress` (grouped progress of every transfer, 4 times per second).

## HTTP downloader

- `GET Range: bytes=0-0` request to learn the size, the suggested name and range support.
- With ranges: split into N segments (configurable, default 4) of at least 8 MiB each, otherwise a single
  stream.
- A segment silent for 60 s is interrupted and restarted; a server ignoring a range on resume makes the
  parcel start over from zero rather than corrupt the file.
- Writes to `name.ext.fret` (preallocated file); segment progress saved to the database every few
  seconds → exact resume after a crash.
- Atomic rename at the end, then inspection on arrival (size + hash when the carrier provides it).

## Plugins

Compiled into the binary, registered at startup in a registry (`internal/plugin`).

```go
type Hoster interface {             // carrier
    Name() string; Title() string; Domains() []string
    Match(u *url.URL) bool
    FreeSlots() int                                   // doors without a subscription (1fichier: 1)
    Check(ctx, link) (FileInfo, error)                // name, weight, availability (waybill)
    Resolve(ctx, link, password, acc *Account) (Delivery, error) // nil acc = free mode
    AccountInfo(ctx, acc) (AccountStatus, error)
}

type Debrid interface {             // forwarder
    Name() string; Title() string
    Hosts(ctx, acc) ([]string, error)                 // supported domains (6 h cache)
    Unrestrict(ctx, link, password, acc) (Delivery, error)
    AccountInfo(ctx, acc) (AccountStatus, error)      // Approved, expiry, points
}
```

Errors are classified (`plugin.ErrorKind`): temporary, dead link, imposed wait (customs), refused key,
quota reached, unsupported, password, subscribers only.

**Resolution chain** (`internal/carriers`), for each departure:

1. approved forwarders supporting the domain, in order; a refused key marks the account "Refused", a
   reached quota sets the account aside for an hour, then the next one is tried;
2. the carrier's premium account; if refused, fall back to free mode;
3. the carrier's free mode (imposed wait → `waiting`, "Held at customs");
4. the direct link. A link without a plugin that returns an HTML page is held rather than downloaded.

**Doors per carrier**: without a forwarder or premium account covering it, a carrier is limited to
`FreeSlots()` parcels at a time; its other parcels wait without blocking the rest of the dock.

**Accounts** (`internal/accounts`): API key encrypted (AES-256-GCM, `data/secret.key`), never returned by
the API (only its last 4 characters); checked when added, then every 12 h.

v1:

| Plugin | Type | Reference source |
| --- | --- | --- |
| AllDebrid | forwarder | docs.alldebrid.com (API v4, `Authorization: Bearer`) |
| Real-Debrid | forwarder | api.real-debrid.com (REST 1.0, numeric error codes) |
| 1fichier | carrier | `api.1fichier.com/v1` API (premium, like rclone); free page parsed like pyLoad |
| Rapidgator | carrier | API v2 (`rapidgator.net/api/v2`), session token from user name and password |
| MEGA | carrier | `g.api.mega.co.nz/cs` API; AES-128-CTR decryption while writing (`Delivery.Decrypt`) |
| Google Drive | carrier | `drive.usercontent.google.com/download` (virus scan form, like gdown); embedded folder view |
| Dropbox | carrier | shared link with `dl=1` |
| MediaFire | carrier | public API 1.5 for info and folders; download link read on the page, like pyLoad |
| Pixeldrain | carrier | official API (`pixeldrain.com/api`), key as basic authentication password |
| WeTransfer | carrier | `api/v4` used by its site (`prepare-download`, then `download`), like transferwee |

**Consignments** (folder links): a carrier that implements `plugin.Folder` lists the files; the dock
replaces the folder link with one parcel per file in the same shipment (at most 1,000 files, like a
shipment), each resolved separately. The folder tree is kept: each parcel stores its subfolder
(`files.subdir`, from `Entry.Dir`); a subfolder entry (`Entry.Folder`) becomes a parcel that is opened in
turn, its files going inside it. Unpacking looks for archives folder by folder.

## Collection (Click'n'Load)

- Separate server (`internal/clicknload`): `GET /jdcheck.js`, `POST /flash/add`, `POST /flash/addcrypted2`.
- `addcrypted2`: the AES-128 key is extracted from the `jk` function with a regular expression (no JS
  engine), initialisation vector = key (imposed by the protocol), links separated by newlines.
- Shipment name: the `package` parameter, otherwise "Collected from <site>"; first password of
  `passwords`.
- **Confirmation** (default): any web page you visit can send links, so the shipment arrives "held" with a
  Ship / Refuse banner on the dock.
- Address: `127.0.0.1:9666` by default (binary), `:9666` in the Docker image, `FRET_COLLECT_ADDR=off` to
  turn it off. Port already taken (JDownloader, pyLoad): Fret starts without collection.

## Inspection on arrival

- Weight: the received size must equal the announced one, otherwise `corrupted` (Damaged parcel).
- Fingerprint (hash): none of the v1 services provides one for an unlocked or free link; the
  `files.checksum` column is ready for a carrier that would.

## Unpacking

- Formats: ZIP (unencrypted), RAR (including RAR5, multi-volume `.partN.rar` and `.rar/.r00`), 7z
  (including `.7z.001`). Pure Go libraries: `archive/zip`, `github.com/nwaples/rardecode/v2`,
  `github.com/bodgit/sevenzip`.
- Triggered when every volume of an archive is delivered; one archive at a time, alongside transfers.
- Passwords tried: the shipment's, then the list saved in the settings, then none.
- Safety: extraction into a temporary folder, then move; absolute paths and `..` refused ("zip slip"),
  symbolic links ignored, no existing file overwritten ("(2)" suffix).
- Failure: missing password or volume → the parcel stays "Delivered" with the reason and a form to retry;
  damaged archive → `corrupted`. "Discard the boxes" option after a successful unpacking.

## Warehouse

- A shipment is *storable* when all its parcels are `finished` or `duplicate`. The dock loop stores the
  storable shipments whose last change is older than `storeAfter` hours (checked every minute; 0 =
  never); `POST /packages/{id}/store` and `POST /warehouse/store` store at once. A `package.stored` event
  removes the shipment from the dock in the interface.
- The dock queries (`/queue`, reordering) only see shipments with `stored_at = 0`; the register
  (`GET /warehouse`) pages through the stored ones, searched in names and links (`instr`, lower case) or
  by parcel number.
- Deleting the files (`DELETE /packages/{id}?files=true`) removes the `finished` parcels and the recorded
  unpacked items, never a `duplicate` (its path belongs to another shipment), then prunes the folders
  left empty, up to the warehouse root (excluded).
- Disk space: `internal/disk` (`statfs` on Linux and macOS, `GetDiskFreeSpaceExW` on Windows).

## API

- REST JSON under `/api/v1`: `/packages`, `/files`, `/accounts`, `/settings`, `/queue` (pause/resume).
- **Every URL is in English**, API and interface alike (`/login`, `/setup`, `/settings`…); the Fret
  lexicon only lives in displayed text.
- Errors: `{"error": {"code", "message"}}`; the code is stable and translated by the interface, the
  message is plain English.
- `GET /api/v1/events` (SSE): progress, status changes, dock state; grouped sending ~4 times/s.
- Hand-written OpenAPI 3.1 specification in `docs/api/openapi.yaml` (validated with Redocly); the
  frontend TypeScript types (`web/src/lib/api.ts`) are mirrored by hand.

## Authentication

- A single user, password set on first run (welcome wizard), stored with argon2id.
- `HttpOnly` cookie session + API tokens for the CLI and scripts.
- `FRET_AUTH=none` option for those already protecting Fret behind a reverse proxy.
- Multiple users: outside v1.

## Configuration

- **Startup** (flags or `FRET_*` variables): listening address, collection port, data folder, default
  warehouse, log level.
- **Everything else** (dock doors, gauge, dock hours, accounts): in the database, editable from the
  interface.

## Docker

- Multi-stage build (node → go) → final non-root `distroless/static` image (~15 MB).
- Volumes: `/data` (database, key) and `/downloads` (warehouse).
- Ports: `8080` (interface) and `9666` (collection).
- User: `nonroot` (uid 65532) by default; to write into a host folder, run the container with
  `user: "1000:1000"` (the shell-less image does not handle `PUID`/`PGID`).
- Healthcheck: `fret healthcheck` (no `curl` in the image).
- Image: `ghcr.io/laidwin/fret`, multi-arch amd64/arm64.

## Interface and languages

- The whole repository is in English. **Code** uses technical terms (`Package`, `File`, `Hoster`,
  `Debrid`, `Queue`); the **Fret lexicon** only appears in the interface, through the translation files.
- i18n: dictionaries `web/src/lib/i18n/en.ts` (reference and fallback) and `fr.ts` (same keys, checked by
  TypeScript), with the logistics lexicon in both languages (dock, parcel, shipment, carrier, forwarder,
  customs…). French if the browser is in French, English otherwise; the choice can be changed in the
  settings. The tracking history is sent as codes (`history.<code>`) with an English fallback text;
  technical error reasons from the services stay in their original language.
- The tokens of `docs/brand/tokens.css` are the base of `web/src/app.css`.

## Release

- `.goreleaser.yaml`: Linux, macOS, Windows binaries (amd64, arm64), archives with license and changelog,
  checksums; GitHub release created **as a draft**.
- `.github/workflows/release.yml`: only on a `v*` tag; runs the CI again, then GoReleaser and the
  multi-architecture Docker image `ghcr.io/laidwin/fret` (`1.0.0`, `1.0`, `latest`).

## Outside v1

Torrent, captchas, multiple users, hot-loaded plugins, external notifications, mobile app.
