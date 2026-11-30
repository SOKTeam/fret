<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo-light.svg" alt="Fret" height="72">
  </picture>
</p>

<p align="center">
  <b>The self-hosted download manager where every file travels as a parcel.</b><br>
  A modern, single-binary alternative to pyLoad, with debrid services, Click'n'Load and unpacking included.
</p>

<p align="center">
  <a href="https://github.com/SOKTeam/fret/actions/workflows/ci.yml"><img src="https://github.com/SOKTeam/fret/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/SOKTeam/fret/releases"><img src="https://img.shields.io/github/v/release/SOKTeam/fret?include_prereleases&label=release" alt="Latest release"></a>
  <a href="https://github.com/SOKTeam/fret/pkgs/container/fret"><img src="https://img.shields.io/badge/image-ghcr.io%2Fsokteam%2Ffret-2496ED?logo=docker&logoColor=white" alt="Docker image"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-AGPL--3.0-blue" alt="License: AGPL-3.0"></a>
  <a href="https://sokteam.github.io/fret/"><img src="https://img.shields.io/badge/docs-sokteam.github.io%2Ffret-ffc400" alt="Documentation"></a>
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27">
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/dock-dark.png"><img src="docs/screenshots/dock-light.png" alt="The dock: three doors busy and one free, the parcels listed by step, and the label of the selected parcel on the right" width="900"></picture>
</p>

---

Paste links into a **shipment**. Each file becomes a **parcel** with its own label and tracking number,
goes through a **dock door**, travels **in transit**, is **delivered** to the **warehouse** (your download
folder) and, if it is an archive, **unpacked**. Fret picks the best route for every parcel (your debrid
service, your premium account, the free mode or the direct link) and keeps going on its own when one fails.

It ships as **one Go binary** (or a Docker image under 20 MB) with the web interface built in, a SQLite
database, a REST API and a command line. No PHP, no Python runtime, no plugin zoo to babysit.

**[Read the documentation](https://sokteam.github.io/fret/)**

## Features

- **Downloads that survive anything**: up to 16 parallel segments per file, exact resume after a network
  cut, a restart or a crash, a size check on arrival, never an overwritten file.
- **The best route, every time**: AllDebrid and Real-Debrid first, then your premium account, the free
  mode, the direct link, with automatic fallbacks when a key is refused or a quota is spent.
- **Eight carriers**: 1fichier, Rapidgator, MEGA, Google Drive, Dropbox, MediaFire, Pixeldrain and
  WeTransfer, folder links included.
- **A dock you control**: dock doors, priorities, a speed gauge, and weekly dock hours to close the dock,
  slow it down or open a night slot.
- **Collection and unpacking**: Click'n'Load from websites and browser extensions; ZIP, RAR and 7z
  unpacked as soon as every volume is in.
- **The warehouse**: delivered shipments leave the dock for a searchable register, with the stock of
  your disk.
- **Built to be automated**: REST API described in OpenAPI, live event stream, API tokens, command line.
- **Secure by default**: argon2id password, cross-site protection, encrypted accounts, rootless
  distroless image. Interface in eight languages, dark and light, accessible.

<table>
  <tr>
    <td width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/new-shipment-dark.png"><img src="docs/screenshots/new-shipment-light.png" alt="New shipment: pasted links are recognised, weighed and checked before departure, with a preview of the label"></picture></td>
    <td width="50%"><picture><source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/parcel-dark.png"><img src="docs/screenshots/parcel-light.png" alt="Parcel detail: four live segments, the tracking history and the stamped label"></picture></td>
  </tr>
  <tr>
    <td align="center"><sub><b>New shipment</b>: links are recognised, weighed and checked before departure</sub></td>
    <td align="center"><sub><b>Parcel detail</b>: label, live segments and tracking history</sub></td>
  </tr>
</table>

## Quick start

```yaml
# compose.yaml
services:
  fret:
    image: ghcr.io/sokteam/fret:latest
    container_name: fret
    restart: unless-stopped
    ports:
      - "8080:8080" # web interface and API
      - "9666:9666" # Click'n'Load collection
    volumes:
      - fret-data:/data
      - fret-downloads:/downloads
    environment:
      TZ: Europe/Paris # time zone of the dock hours

volumes:
  fret-data:
  fret-downloads:
```

```sh
docker compose up -d
```

Open <http://localhost:8080>, choose your password, and send your first shipment. Linux binaries (amd64,
arm64) are on the [releases](https://github.com/SOKTeam/fret/releases) page.

Next: [installation options](https://sokteam.github.io/fret/guide/installation) (host folders, systemd),
[your first shipment](https://sokteam.github.io/fret/guide/first-shipment), and
[reverse proxy](https://sokteam.github.io/fret/operate/reverse-proxy) setups.

## Documentation

| | |
| --- | --- |
| [Getting started](https://sokteam.github.io/fret/guide/what-is-fret) | What Fret is, installation, your first shipment |
| [Using Fret](https://sokteam.github.io/fret/use/dock) | The dock, shipments, carriers, warehouse, unpacking, collection, settings |
| [Operating Fret](https://sokteam.github.io/fret/operate/configuration) | Configuration, reverse proxy, security, backups, upgrades, troubleshooting |
| [Reference](https://sokteam.github.io/fret/reference/cli) | CLI, REST API, statuses, supported services, glossary |
| [Contributing](https://sokteam.github.io/fret/contribute/development) | Development, architecture, writing a plugin, releasing |

The sources of the documentation are in [`docs/`](docs/), readable on GitHub too.

## The Fret vocabulary

The interface speaks logistics. The essentials:

| You know it as | In Fret |
| --- | --- |
| Download queue | **The dock** |
| Package / link group | **Shipment** |
| File | **Parcel** (`FR-0042`) |
| File hoster | **Carrier** |
| Debrid service | **Forwarder** |
| Download folder | **Warehouse** |

Every term is in the [glossary](https://sokteam.github.io/fret/reference/glossary).

## Status

Fret 1.0 is the first public version. Next on the list: aisles in the warehouse, notifications and an
import from pyLoad; torrents, captchas and multiple users are out of scope. See the
[roadmap](https://sokteam.github.io/fret/project/roadmap) and the [changelog](CHANGELOG.md).

## Contributing

Bug reports, ideas and pull requests are welcome: read [CONTRIBUTING.md](CONTRIBUTING.md) first. New
hosters are the most useful contributions: see
[writing a plugin](https://sokteam.github.io/fret/contribute/plugins).

Please report vulnerabilities privately, never in a public issue: see [SECURITY.md](SECURITY.md).

## License

Fret is free software under the [GNU Affero General Public License v3.0](LICENSE). You may use, modify
and redistribute it; a modified version offered as an online service must publish its source code.

<sub>Thanks to pyLoad, JDownloader and rclone, whose work documented the protocols and services Fret
talks to.</sub>
