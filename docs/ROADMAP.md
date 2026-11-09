# Fret roadmap

> v1 of 2026-11-07. Details of what shipped: [`CHANGELOG.md`](../CHANGELOG.md). Technical reference: [`ARCHITECTURE.md`](ARCHITECTURE.md).

Each milestone produces a **usable** version and ends with a concrete demo.
Milestones are done in order; within a milestone, the order of tasks is indicative.

| Milestone | Version | In one sentence | State |
| --- | --- | --- | --- |
| 1. Foundation | 0.1 | The binary starts, serves an empty interface and an API, locally and in Docker | done |
| 2. The dock | 0.2 | Paste direct links, they download with resume and live tracking | done |
| 3. Carriers | 0.3 | 1fichier, AllDebrid and Real-Debrid work | done |
| 4. Collection and unpacking | 0.4 | Click'n'Load, inspection on arrival and archive extraction | done |
| 5. Finishing | 1.0 | Complete screens, EN/FR, documentation, first public version | ready, release awaiting approval |

---

## 1. Foundation (0.1)

**Goal**: lay all the plumbing once and for all, without downloading yet.

- Repository: Go module `github.com/laidwin/fret`, layout from `ARCHITECTURE.md`, `Makefile`
  (`dev`, `build`, `test`, `lint`), golangci-lint, Prettier/ESLint on the web side.
- `cmd/fret`: `serve` and `version` commands; configuration through flags and `FRET_*` variables.
- `store`: SQLite (WAL mode), embedded migrations, sqlc; tables for packages, files, segments, tracking,
  accounts, settings.
- `core`: domain types, statuses, state machine (tested).
- `events`: internal bus; `api`: router, `/api/v1/health`, SSE stream, JSON error handling.
- Authentication: first-run wizard (password), cookie session, API tokens, `FRET_AUTH=none`.
- `web`: static SvelteKit embedded, tokens from `docs/brand/tokens.css` in `app.css`, fonts, app shell
  (navigation, Night dock / Day dock themes), "Empty dock" screen.
- Docker: multi-stage Dockerfile, `distroless` image, example `compose.yaml`.
- GitHub Actions CI: Go tests, lint, web build, image build.

**Demo**: `docker compose up` → sign-in page → first password → empty dock in Fret's colours.

## 2. The dock (0.2)

**Goal**: the heart of the product, with direct HTTP links.

- `transfer`: size and range-support probe, segmented download, preallocated `.fret` file, progress
  saving, resume after a stop or crash, atomic rename.
- Retries (Missed delivery) with backoff; dead link detection (Return to sender).
- `queue`: scheduler, Express / Standard / Overnight priorities, dock doors (global), global and
  per-parcel pause/resume, gauge (speed limit), resume on restart.
- Duplicate detection (Already in the warehouse), safe file names, warehouse folder per shipment.
- API: create a shipment from a list of links, list, reorder, pause, delete.
- Interface: **New shipment** screen (simple waybill), **The dock** screen (doors + columns), live
  progress over SSE, **Parcel detail** screen (segments, tracking history).
- CLI: `fret add <url>…`, `fret status`.

**Demo**: paste 5 direct links, stop the container mid-transfer, start it again → everything resumes and
ends **Delivered**.

## 3. Carriers and forwarders (0.3)

**Goal**: real-world use, beyond direct links.

- `plugin`: Hoster / Debrid / Crawler interfaces, registry, resolution chain
  (crawler → forwarder → carrier → direct HTTP).
- Accounts: encrypted storage, verification (Approved, quota, expiry), **Carriers** screen.
- Forwarders: **AllDebrid**, **Real-Debrid**.
- Carrier: **1fichier** (free with an imposed wait = Held at customs, and premium).
- Dock doors per carrier; availability check in the waybill (name, weight, online / offline before
  departure).
- Plugin tests on recorded HTTP responses, without depending on the real services in CI.

**Demo**: a 1fichier link goes through AllDebrid, travels in transit and arrives Delivered; a dead link
ends in Returns.

## 4. Collection and unpacking (0.4)

**Goal**: browser integration and processing of received files.

- `clicknload`: `:9666` server, `/jdcheck.js`, `/flash/add`, `/flash/addcrypted2`; collected shipments
  wait for confirmation (or leave directly depending on the setting).
- Inspection on arrival: size, hash when the carrier provides it, Damaged parcel status.
- `unpack`: ZIP / RAR (RAR5, multi-volume) / 7z unpacking, triggered when every volume is delivered,
  passwords (the shipment's, then the saved list), "Discard the boxes" option.
- Interface: **Unpacked** step and matching column, collection and unpacking settings.

**Demo**: a click on a website's Click'n'Load button → the shipment appears at the dock → a 3-volume
archive is delivered then unpacked automatically.

## 5. Finishing (1.0)

**Goal**: a version that can be offered to others.

- Complete **Settings** screen, including **Dock hours** (windows and gauge per window, Overnight
  departures).
- Interface faithful to `docs/brand/identity.html`: labels with barcodes, stamps, empty states, mobile
  responsive, accessibility (contrast, keyboard).
- EN / FR i18n with the logistics lexicon in both languages.
- More carriers: Rapidgator (premium account), MEGA, Google Drive, Dropbox, MediaFire, Pixeldrain,
  WeTransfer; folder links split into parcels (consignments).
- Documentation: README, installation (Docker, binary), configuration, writing a plugin, `openapi.yaml`.
- Open source project: license, CONTRIBUTING, issue templates, CHANGELOG.
- Release: GoReleaser releases (Linux/macOS/Windows binaries, amd64/arm64), multi-arch image
  `ghcr.io/laidwin/fret`.

**Demo**: someone else installs Fret from the README alone and downloads their first shipment.

---

## Next: the Warehouse screen (agreed, to be detailed)

The identity already has a **Warehouse** tab (`docs/brand/identity.html`) with no screen behind it. Its
purpose, agreed on 2026-11-09: the dock keeps what moves, the warehouse keeps what has arrived.

- **Delivery register**: a fully delivered (and unpacked) shipment leaves the dock and is *stored* in the
  warehouse, automatically after a delay or with a "Store" action (choice still open). The dock then
  only shows active work: at the dock, in transit, returns, held.
- In the register: search by name, link or parcel number; filters by date, carrier, folder; shipments
  with their consignment tree; actions: ship again, unpack again, remove from the list, delete the files.
  It answers "did I already download this?" (duplicates are already detected, but not visible).
- **Stock status** at the top: free and used disk space of the warehouse, weight per folder, what was
  delivered this week.

To be decided: storing rule (automatic delay or manual), cleanup of the register (e.g. after 30 days,
files kept), how a stored shipment comes back to the dock.
Technical needs: a "stored" state for packages, disk space (a separate implementation on Windows), a
paginated and searchable list in the API, the screen, and updates to `identity.html` and `DIRECTION.md`.

Later on the same screen: **aisles** (named destinations such as Films, Series, ISO, with sorting rules
by extension, carrier or name pattern, chosen in New shipment) and delivery statistics.

## After 1.0 (not planned)

More carriers and forwarders, notifications (ntfy, webhooks), import from pyLoad, multiple users,
captchas, torrent.
