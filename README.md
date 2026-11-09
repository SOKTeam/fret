<p align="center">
  <img src="docs/brand/logo/fret-logotype.svg" alt="Fret" height="72">
</p>

<p align="center">
  <b>The self-hosted download manager where every file travels as a parcel.</b><br>
  A modern, single-binary alternative to pyLoad, with debrid services, Click'n'Load and unpacking included.
</p>

<p align="center">
  <a href="https://github.com/laidwin/fret/actions/workflows/ci.yml"><img src="https://github.com/laidwin/fret/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/laidwin/fret/releases"><img src="https://img.shields.io/github/v/release/laidwin/fret?include_prereleases&label=release" alt="Latest release"></a>
  <a href="https://github.com/laidwin/fret/pkgs/container/fret"><img src="https://img.shields.io/badge/image-ghcr.io%2Flaidwin%2Ffret-2496ED?logo=docker&logoColor=white" alt="Docker image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-blue" alt="License: AGPL-3.0"></a>
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27">
</p>

<p align="center">
  <img src="docs/screenshots/dock.png" alt="The dock: four doors busy, parcels sorted into At the dock, In transit, Delivered, Unpacked and Returns" width="900">
</p>

---

Paste links into a **shipment**. Each file becomes a **parcel** with its own label and tracking number,
goes through a **dock door**, travels **in transit**, is **delivered** to the **warehouse** (your download
folder) and, if it is an archive, **unpacked**. Fret picks the best route for every parcel (your debrid
service, your premium account, the free mode or the direct link) and keeps going on its own when one fails.

It ships as **one Go binary** (or a ~15 MB Docker image) with the web interface built in, a SQLite
database, a REST API and a CLI. No PHP, no Python runtime, no plugin zoo to babysit.

## Contents

- [Why Fret](#why-fret)
- [Features](#features)
- [Quick start](#quick-start)
- [First steps](#first-steps)
- [Command line](#command-line)
- [Configuration](#configuration)
- [Supported services](#supported-services)
- [The Fret vocabulary](#the-fret-vocabulary)
- [Documentation](#documentation)
- [Development](#development)
- [Status and roadmap](#status-and-roadmap)
- [Contributing](#contributing) · [Security](#security) · [License](#license)

## Why Fret

pyLoad and JDownloader do the job, but they show their age: heavy runtimes, dated interfaces, fragile
plugins. Fret keeps what matters for a home server and does it carefully:

| | Fret |
| --- | --- |
| **Install** | One static binary or one Docker image, nothing else to install |
| **Downloads** | Segmented, disk space reserved up front, exact resume after a cut, a stop or a crash |
| **Routing** | Debrid first, then premium, then free, then direct, with automatic fallbacks |
| **Interface** | Live, responsive, accessible (WCAG AA), dark and light, English and French |
| **Footprint** | ~15 MB image, SQLite in a single file, easy to back up |
| **Automation** | REST API with OpenAPI description, live event stream, API tokens, CLI |

## Features

### Downloads that survive anything

- Up to 16 parallel segments per file, exact resume after a network cut, a restart or a crash.
- Stalled segments restarted automatically; servers that ignore ranges never corrupt a file.
- Inspection on arrival: the received size must match, otherwise the parcel is marked damaged.
- Duplicate detection (same link, same name): an existing file is never overwritten.

### A dock you control

- **Dock doors**: how many parcels travel at once, globally and per carrier.
- **Priorities**: Express (next free door), Standard, Overnight.
- **Gauge**: a global speed limit, changeable live.
- **Dock hours**: weekly windows to close the dock, reduce the speed or open a night slot.
- Pause, resume, reorder, retry, per parcel or per shipment.

### The warehouse

- Delivered shipments leave the dock for the **warehouse**, 24 hours after their last parcel (adjustable,
  or never) or at once with **Store**: the dock only shows what is moving.
- A **register** to search by name, link or parcel number, filter by carrier and period, see each
  shipment's folder tree, unpack again, remove an entry or delete its files (unpacked content included).
- **Stock** at a glance: free disk space, what is stored, what arrived this week, the heaviest folders.

### Carriers and forwarders

- **AllDebrid** and **Real-Debrid** forwarders.
- Eight carriers: **1fichier**, **Rapidgator**, **MEGA**, **Google Drive**, **Dropbox**, **MediaFire**,
  **Pixeldrain** and **WeTransfer**.
- **Consignments**: a folder link (MEGA, Google Drive, MediaFire, Pixeldrain) is split into one parcel per
  file, each taking the best route; the folder tree is rebuilt in the warehouse.
- Accounts encrypted at rest (AES-256-GCM), checked when added and every 12 hours.
- Refused key, exhausted quota, imposed wait? Fret moves on to the next route by itself.

### Collection (Click'n'Load)

- Compatible with websites and browser extensions that send links to JDownloader
  (`/flash/add`, `/flash/addcrypted2`).
- Collected shipments wait for your confirmation by default, so no web page can fill your dock.

### Unpacking

- ZIP, RAR (RAR5 and multi-volume) and 7z (including `.001` volumes), as soon as every volume is in.
- Passwords tried from the shipment, then from your saved list; optional "Discard the boxes".
- Safe extraction: no path escape, symbolic links ignored, no file overwritten.

### Secure by default

- Single-user password (argon2id), `HttpOnly` sessions, API tokens for scripts.
- Cross-site request protection, sign-in rate limiting, rootless distroless image.
- `FRET_AUTH=none` when an authenticating reverse proxy already sits in front.

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/new-shipment.png" alt="New shipment: pasted links are recognised, weighed and checked before departure"></td>
    <td width="50%"><img src="docs/screenshots/parcel.png" alt="Parcel detail: label with barcode, live segments and tracking history"></td>
  </tr>
  <tr>
    <td align="center"><sub><b>New shipment</b>: links are recognised, weighed and checked before departure</sub></td>
    <td align="center"><sub><b>Parcel detail</b>: label, live segments and tracking history</sub></td>
  </tr>
</table>

## Quick start

### Docker Compose (recommended)

```yaml
# compose.yaml
services:
  fret:
    image: ghcr.io/laidwin/fret:latest
    container_name: fret
    restart: unless-stopped
    ports:
      - "8080:8080" # web interface and API
      - "9666:9666" # Click'n'Load collection
    volumes:
      - fret-data:/data
      - fret-downloads:/downloads
    environment:
      TZ: Europe/Paris # time zone used by the dock hours

volumes:
  fret-data:
  fret-downloads:
```

```sh
docker compose up -d
```

To deliver into a folder of the host, mount it on `/downloads` and run the container as the folder's
owner (`user: "1000:1000"`); see [Installing Fret](docs/install.md#delivering-into-a-host-folder).

### Docker

```sh
docker run -d --name fret -p 8080:8080 -p 9666:9666 \
  -v fret-data:/data -v fret-downloads:/downloads \
  ghcr.io/laidwin/fret:latest
```

### Binary

Download the archive for your platform (Linux, macOS, Windows; amd64 or arm64) from the
[releases](https://github.com/laidwin/fret/releases), then:

```sh
./fret serve -data-dir /var/lib/fret -download-dir /srv/downloads
```

A systemd unit, reverse proxy examples (Caddy, nginx) and backup advice are in
[docs/install.md](docs/install.md).

## First steps

1. Open <http://localhost:8080> and **choose your password**.
2. In **Carriers**, add the API key of your debrid service (AllDebrid, Real-Debrid) or of your 1fichier
   premium account. Without any key, Fret still downloads direct links and free 1fichier files.
3. Click **New shipment**, paste your links, pick a folder and a priority, then **Ship**.
4. Follow your parcels on **The dock**; open one to see its segments and its tracking history.
5. Optional: point your Click'n'Load browser extension at Fret (port `9666`) to send links in one click.

## Command line

The same binary drives a running Fret through its API. Create a token in **Settings › API tokens**:

```sh
export FRET_URL=http://localhost:8080 FRET_TOKEN=fret_…

fret add https://1fichier.com/?abcd1234                          # one link
fret add -name "Series" -dir series/doc -priority express URL…   # with options
cat links.txt | fret add -                                       # links from standard input
fret status                                                      # the dock at a glance
```

```text
DOCK OPEN · doors 1/1 · 2.0 MB/s · gauge 2.0 MB/s

Old backup
  FR-0001  Return to sender    -         ?  old-backup-2019.zip
Ubuntu 24.04
  FR-0002  In transit        10%  314.6 MB  ubuntu-24.04.3-desktop-amd64.iso
Holiday photos
  FR-0003  At the dock         -         ?  holiday-photos-2024.zip
```

## Configuration

Startup settings come from environment variables (or the matching `fret serve` flags); everything else
(doors, gauge, dock hours, accounts, unpacking) is edited live in the interface.

| Variable | Default | Purpose |
| --- | --- | --- |
| `FRET_ADDR` | `:8080` | Address of the interface and the API |
| `FRET_COLLECT_ADDR` | `127.0.0.1:9666` (`:9666` in Docker) | Click'n'Load collection, `off` to disable |
| `FRET_DATA_DIR` | `./data` (`/data` in Docker) | SQLite database and encryption key |
| `FRET_DOWNLOAD_DIR` | `./downloads` (`/downloads` in Docker) | The warehouse: root of every download |
| `FRET_AUTH` | `password` | `none` behind an authenticating reverse proxy |
| `FRET_LOG_LEVEL` / `FRET_LOG_FORMAT` | `info` / `text` | Logging (`debug`…`error`, `text` or `json`) |
| `TZ` | system | Time zone of the dock hours |

Full reference: [docs/configuration.md](docs/configuration.md).

## Supported services

| Service | Role | Account | Notes |
| --- | --- | --- | --- |
| Direct HTTP(S) | Built in | None | Any direct link, segmented when the server allows ranges |
| [AllDebrid](https://alldebrid.com) | Forwarder (debrid) | API key | Unlocks every hoster it supports |
| [Real-Debrid](https://real-debrid.com) | Forwarder (debrid) | API token | Unlocks every hoster it supports |
| [1fichier](https://1fichier.com) | Carrier (hoster) | Optional API key | Premium via the official API; free mode with its imposed wait |
| [Rapidgator](https://rapidgator.net) | Carrier (hoster) | User name and password | Premium via API v2; free mode needs a captcha, so not supported |
| [MEGA](https://mega.nz) | Carrier (hoster) | None | Public files and folders, decrypted while downloading; free transfer quota per IP |
| [Google Drive](https://drive.google.com) | Carrier (hoster) | None | Files and folders shared with "anyone with the link", large-file warning handled |
| [Dropbox](https://www.dropbox.com) | Carrier (hoster) | None | Shared links; a shared folder arrives as a zip built by Dropbox |
| [MediaFire](https://www.mediafire.com) | Carrier (hoster) | None | Files (password-protected too) and folders |
| [Pixeldrain](https://pixeldrain.com) | Carrier (hoster) | Optional API key | Files and lists via the official API; the key lifts the free limits |
| [WeTransfer](https://wetransfer.com) | Carrier (hoster) | None | Whole transfer: one file, or a zip when it holds several |

More hosters and services are welcome: [writing a plugin](docs/plugins.md) takes one Go file and its test.

## The Fret vocabulary

The interface speaks logistics. Here is the translation:

| You know it as | In Fret |
| --- | --- |
| Download queue | **The dock** |
| Package / link group | **Shipment** |
| File | **Parcel** (`FR-0042`) |
| Simultaneous download slot | **Dock door** |
| Speed limit | **Gauge** |
| File hoster (1fichier…) | **Carrier** |
| Folder link | **Consignment** |
| Debrid service (AllDebrid…) | **Forwarder** |
| Hoster wait time | **Held at customs** |
| Retry after an error | **Missed delivery** |
| Dead link | **Return to sender** |
| Download folder | **Warehouse** |
| Click'n'Load | **Collection** |
| Extraction | **Unpacking** |

The full lexicon, colours and typography are in the [brand direction](docs/brand/DIRECTION.md).

## Documentation

| | |
| --- | --- |
| [Installing](docs/install.md) | Docker, binary, systemd, reverse proxy, backup |
| [Configuring](docs/configuration.md) | Variables, dock, dock hours, accounts, collection, unpacking |
| [Writing a plugin](docs/plugins.md) | Adding a file hoster or a debrid service |
| [API](docs/api/openapi.yaml) | OpenAPI 3.1 description of the REST API and the SSE event stream |
| [Architecture](docs/ARCHITECTURE.md) | Technical choices and inner workings |
| [Roadmap](docs/ROADMAP.md) · [Changelog](CHANGELOG.md) | What is done, what comes next |
| [Brand](docs/brand/DIRECTION.md) | Lexicon, colours, typography, logo |

## Development

Requirements: Go 1.27, Node 24 with [pnpm](https://pnpm.io) 12, [sqlc](https://sqlc.dev) and [golangci-lint](https://golangci-lint.run) 2.

```sh
make dev-api   # API on :8080
make dev-web   # interface on :5173 with hot reload (second terminal)
make test      # Go tests (race detector on)
make lint      # golangci-lint, svelte-check, ESLint, Prettier
make build     # full binary in bin/fret
make docker    # local image fret:dev
```

Under the hood: Go standard library HTTP routing, Server-Sent Events, SQLite through the pure-Go
`modernc.org/sqlite` (no CGO) with `sqlc`-generated queries, and a SvelteKit 3 / Svelte 5 interface
compiled to static files and embedded in the binary. The [architecture notes](docs/ARCHITECTURE.md)
explain the details.

## Status and roadmap

Fret 1.0 covers everything above. Next on the list: more carriers and forwarders, notifications
(ntfy, webhooks) and an import from pyLoad. Torrents, captchas and multiple users are out of scope for
now. See the [roadmap](docs/ROADMAP.md).

## Contributing

Bug reports, ideas and pull requests are welcome; please read [CONTRIBUTING.md](CONTRIBUTING.md) first.
New hosters are the most useful contributions: see [writing a plugin](docs/plugins.md).

## Security

Please report vulnerabilities privately, never in a public issue: see [SECURITY.md](SECURITY.md).

## License

Fret is free software under the [GNU Affero General Public License v3.0](LICENSE). You may use, modify
and redistribute it; a modified version offered as an online service must publish its source code.

<sub>Thanks to pyLoad, JDownloader and rclone, whose work documented the protocols and services Fret
talks to.</sub>
