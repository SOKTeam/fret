# Roadmap

Fret 1.0 is the first public version: everything in this documentation works today. This page says
where Fret goes next. It is a direction, not a promise of dates; ideas and votes are welcome in the
[issues](https://github.com/opalehq/fret/issues).

## Fret 1.0

- The dock: dock doors, priorities, gauge, dock hours, segmented downloads with exact resume.
- Two forwarders (AllDebrid, Real-Debrid) and eight carriers (1fichier, Rapidgator, MEGA, Google Drive,
  Dropbox, MediaFire, Pixeldrain, WeTransfer), with folder links for four of them.
- Collection (Click'n'Load) and unpacking (ZIP, RAR, 7z).
- The warehouse: storing delivered shipments, a searchable register, the stock of the disk.
- Interface in eight languages, REST API with OpenAPI, command line, Docker image and binaries.

The details are in the [changelog](changelog.md).

## Next: the warehouse

- **Aisles**: named destinations (Films, Series, ISO…) with sorting rules by extension, carrier or name,
  chosen in New shipment.
- **Register cleanup**: forget old entries automatically after a chosen delay.
- **Statistics**: deliveries over time, by carrier and by forwarder.
- **With S.O.K Server**: Fret tells [S.O.K Server](https://github.com/opalehq/S.O.K) when a shipment is
  delivered, so that it sorts the files into your media library at once. Today S.O.K Server can already
  watch the warehouse folder: it skips files still being carried or unpacked.

## Later

- More carriers and forwarders.
- **Notifications** when a shipment is delivered or fails: ntfy, webhooks.
- **Import from pyLoad**: bring over the queue and the accounts.

## Not planned

These are out of scope for now, to keep Fret simple and safe:

- torrents and magnet links;
- solving captchas;
- several users with separate accounts;
- plugins loaded at runtime (plugins are compiled in, reviewed and tested);
- a mobile app (the interface works on phones).
