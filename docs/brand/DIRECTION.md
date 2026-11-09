# Fret brand direction

> Chosen on 2026-11-07 among five universes (Fret, Pli, Terminus, Brigade, Downlink, Paddock).
> Explorations kept in `explorations/` (in French, as they were made).

## Principle

Like Fanzine with its newsstand, **the metaphor is the app's vocabulary**: from the name to the labels,
everything speaks logistics. Each file travels as a parcel, and the shipment is tracked until it is
unpacked. *Fret* is French for freight.

## Lexicon

The interface speaks English (default) and French; the metaphor is the same in both languages.

| pyLoad / technical | English | French |
|---|---|---|
| File | Parcel no. FR-0042 | Colis n° FR-0042 |
| Package | Shipment | Envoi |
| Hoster (1fichier…) | Carrier | Transporteur |
| Debrid (AllDebrid, Real-Debrid…) | Forwarder | Transitaire |
| Queue | The dock | Le quai |
| Simultaneous slot | Dock door | Porte de quai |
| Speed limit | Gauge | Gabarit |
| Click'n'Load | Collection | Collecte |
| Extraction | Unpacking | Déballage |
| Integrity check | Inspection on arrival | Contrôle à réception |
| Dead link | Return to sender | Retour expéditeur |
| Add links | New shipment | Nouvel envoi |
| Link list | Waybill | Bordereau |
| Destination folder | Warehouse | Entrepôt |
| Folder link | Consignment | Groupage |

Tracking steps of a parcel: **Picked up → In transit → Delivered → Unpacked** (+ **Returns**)
In French: *Pris en charge → En transit → Livré → Déballé* (+ *Retours*).

## Identity (v1, approved on 2026-11-07)

Full visual reference: [`identity.html`](identity.html) (logo, colours, type, statuses, components, 5 screens).

### Logo (`logo/`)

| File | Use |
|---|---|
| `fret-icon.svg` | Reference icon (yellow plate, stencil F, barcode) |
| `fret-icon-inverse.svg` | On a yellow background |
| `fret-icon-mono.svg` | Print, monochrome |
| `fret-favicon.svg` | 16 px, simplified version |
| `fret-logotype.svg` | Icon + "FRET" (Big Shoulders Stencil 900) |

Construction: 64 grid, radius 6, stencil bridges of 3, 7-bar barcode aligned with the foot of the stem.

### Colours (`tokens.css`)

- **Night dock** (default): asphalt `#111213`, bitumen `#18191B`, chalk `#EFEEE8`, concrete `#A3A199`, grey `#8A8982`.
- **Day dock**: slab `#EBEBE6`, white cardboard `#FFFFFF`, asphalt `#111213`, concrete `#55544F`, grey `#6B6A64`, ochre `#7A5D00` (accent text).
- **Signal yellow** `#FFC400`: actions only, always as a background with asphalt text.
- **Label** `#F4F3EC`: every parcel is shown on label paper.
- **Stamps**: delivered green, return red, customs/forwarder blue, missed delivery orange.

### Typography

Big Shoulders Stencil Display (titles, stamps, capitals) · IBM Plex Sans Condensed (interface) ·
IBM Plex Mono (numbers, speeds, times, paths) · Libre Barcode 128 (labels, generated from the parcel number).

## Statuses (reference for the labels in code)

| Engine state | English label | Stamp | French label | Colour |
|---|---|---|---|---|
| `queued` | At the dock | AT THE DOCK | À quai | concrete |
| `resolving` | Picked up | PICKED UP | Chez le transitaire | blue |
| `waiting` | Held at customs | CUSTOMS · 45 S | Retenu en douane | blue |
| `downloading` | In transit | IN TRANSIT | En transit | yellow |
| `retrying` | Missed delivery | MISSED DELIVERY | Avis de passage | orange |
| `paused` | Held at the dock | HELD | Bloqué au quai | concrete |
| `verifying` | Inspection on arrival | INSPECTION | Contrôle à réception | yellow |
| `extracting` | Unpacking | UNPACKING | Déballage | yellow |
| `finished` | Delivered · unpacked | DELIVERED | Livré · déballé | green |
| `offline` | Return to sender | RETURN TO SENDER | Retour expéditeur | red |
| `corrupted` | Damaged parcel | DAMAGED | Colis endommagé | red |
| `duplicate` | Already in the warehouse | ALREADY RECEIVED | Déjà en entrepôt | concrete |

Other terms: **Approved** / *Agréé* (valid forwarder), **Closed** / *Fermé* (carrier out of service),
**Empty dock** / *Quai vide* (empty state), **Dock hours** / *Horaires du quai* (speed schedule),
**Discard the boxes** / *Jeter les cartons* (delete archives after unpacking), priorities
**Standard / Express / Overnight** (*Standard / Express / De nuit*).

## Reference screens

- **The dock**: dock doors (slots) + columns At the dock / In transit / Delivered / Unpacked / Returns.
- **New shipment**: waybill (pasted links → detected parcels, carrier, weight, availability), shipping options, label preview.
- **Parcel detail**: label, segments, timestamped tracking history.
- **Warehouse**: stock (disk, in stock, this week, heaviest folders) then the register of stored
  shipments, on label paper, with search and filters. Built in the app; not drawn in `identity.html` yet.
- **Carriers**: forwarders (debrid) then carriers (hosters) with a state stamp.
- **Settings**: gauge, dock doors, dock hours, warehouse & collection.

## Name

`fret`: CLI `fret add <url>`, image `ghcr.io/laidwin/fret`. GitHub account `fret` available; notable
namesake: NASA FRET (requirements tool, different field).
