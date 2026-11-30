# Changelog

## What 1.0.0 brings, in short

From 1.0.0 on, the notes of each version are written from its commits when it is released, above this
summary. Versions follow [semantic versioning](https://semver.org/).

### Added
- **Warehouse** screen: delivered shipments are stored away from the dock after a delay (24 hours by
  default, adjustable or never) or with **Store**; a searchable register (name, link, parcel number,
  carrier, period) with unpack again, remove from the register and delete the files (unpacked content
  included); stock: disk space, stored shipments, deliveries of the week, heaviest folders.
- **Dock hours**: weekly windows to close the dock, reduce the gauge or open the night slot for
  "Overnight" shipments; time zone set with `TZ`.
- **Interface in eight languages**, those of the SOKTeam family: English, French, German, Spanish,
  Italian, Polish, Portuguese (Portugal) and Russian, with the logistics lexicon and the informal
  address in each; the browser language by default, otherwise English, with a choice in the settings;
  plurals, sizes, speeds and dates written the way each language writes them; tracking history
  translated from codes sent by the server.
- Code 128 barcode on parcel labels.
- Seven new carriers: **Rapidgator** (premium account: user name and password), **MEGA** (public files
  and folders, decrypted while downloading), **Google Drive**, **Dropbox**, **MediaFire**, **Pixeldrain**
  (optional API key) and **WeTransfer**.
- **Consignments**: a folder link (MEGA, Google Drive, MediaFire, Pixeldrain) is split into one parcel per
  file in the same shipment, keeping the folder tree (subfolders, archives unpacked where they are).
- Accounts made of a user name and a password (or premium key); carriers with public links only show no
  account form.
- Documentation: installation, configuration, writing plugins, OpenAPI description of the API.
- Open source project files: AGPL-3.0 license, contribution guide, security policy, issue templates;
  release configuration (GoReleaser, multi-architecture image).

### Changed
- The whole repository is in English (code, logs, API errors, CLI, docs); English is the default
  interface language.
- `FRET_COLLECTE_ADDR` and `-collecte-addr` renamed to `FRET_COLLECT_ADDR` and `-collect-addr`.
- Secondary text contrast raised to WCAG AA (4.5:1) in both themes.
- The interface is built with pnpm (`pnpm-lock.yaml`) instead of npm.
- Carriers are shown by their name (Google Drive) rather than their identifier (googledrive).
- Fret joins the **SOKTeam** family, next to S.O.K: repository `SOKTeam/fret`, Go module
  `github.com/sokteam/fret`, image `ghcr.io/sokteam/fret`, documentation `sokteam.github.io/fret`.
- **New look**, the SOKTeam design shared with S.O.K Server: Geist and Geist Mono, dark by default
  (light follows the system), the navigation in words with a count on each, screen titles written as a
  sentence, keys lit from above, dotted sheets, a signal yellow accent and a new logo (the S.O.K cube,
  sealed with yellow tape). On the right of every screen, the selected item is shown on a scene: a
  parcel is a real shipping label laid on its drop zone, stamped in ink at each step of its journey.
- The dock doors are rows of the list, a free door included; the actions follow the list.
- **Settings** laid out like S.O.K Server: a section per theme, one setting per line (choices in words,
  switches), a live preview of the dock hours on the right. Changes apply at once; edited dock hours
  are saved with a button.

### Fixed
- An empty file (0 bytes) is delivered instead of failing with "range refused" (HTTP 416 on the probe).
- Links typed in **New shipment** keep their `#fragment`: MEGA links carry their key there.

## [0.4.0] - collection and unpacking
- Click'n'Load collection (`/flash/add`, `/flash/addcrypted2`) with confirmation of received shipments.
- Automatic unpacking of ZIP, RAR (RAR5, multi-volume) and 7z, saved passwords, "Discard the boxes"
  option, manual retry with a password.

## [0.3.0] - carriers
- 1fichier (free and premium), AllDebrid and Real-Debrid plugins; encrypted and verified accounts.
- Resolution chain with fallbacks, doors per carrier, customs, waybill check.

## [0.2.0] - the dock
- Segmented downloader with exact resume, gauge, stalled transfers restarted.
- Dock: doors, priorities, missed deliveries, returns to sender, duplicates, resume on restart.
- `fret add` and `fret status` CLI; The dock, New shipment and Parcel detail screens.

## [0.1.0] - foundation
- Single binary (REST API, SSE stream, embedded UI), SQLite, authentication, Docker, CI.
