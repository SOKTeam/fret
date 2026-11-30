# Brand

Fret's identity in one page: the family it belongs to, its signature, the logo, the colours and the
type. Use it when you change the interface, write documentation or make anything that speaks for Fret.

## The family

Fret is part of **SOKTeam**, with [S.O.K](https://github.com/SOKTeam/S.O.K). Both follow the same art
direction, so that they look like one family: the same colours and type, the same calm. A product
chooses only its accent, and its signature.

| | S.O.K | Fret |
| --- | --- | --- |
| What it does | Sorts a media library for Plex, Jellyfin, Kodi | Downloads files, each one as a parcel |
| Accent | Coral `#FB6048` | Signal yellow `#FFC400` |
| The scene shows | A poster, lit by its own colour | A parcel label on its drop zone, stamped at each step |

What the family shares, on every screen:

- **The title is a sentence**, in two tones: "4 parcels" then "in transit." in the muted tone, with a
  line of capitals above it (the state of the dock) and one line under it that explains.
- **The typographic navigation**: the screens are words, with their count in superscript.
- **The scene**: the column on the right shows the selected item, large and lit from above, with its
  shadow on the floor and the details under it on a **dotted sheet**.
- **The 1px key**: a full face, a 1px light on top and a 1px shadow under it.
- **Calm**: nothing blinks, nothing shouts. States are written with an icon and a word, never with the
  colour alone.

## The signature: the parcel label

Where S.O.K shows a poster, Fret shows the **label** of the selected parcel, laid on a **drop zone**
marked on the floor by four yellow corners. The label is a real shipping label: the parcel number,
a 2D code, a black routing band with the door, the carrier, a Code 128 barcode, and a **tracking stub**
that collects a **stamp** for each step of the journey, with its time.

The same paper and the same stamps are used for the carriers (a carrier tag stamped "Approved",
"No account"…) and for the label preview of a new shipment.

## The idea

**The metaphor is the vocabulary.** Each file travels as a parcel, and its shipment is tracked until it
is unpacked. *Fret* is French for freight.

- The interface says **parcel**, **shipment**, **dock**, **carrier**, never "file", "package",
  "queue" or "hoster". The code and the API keep the technical words.
- The same metaphor holds in every language: *colis*, *envoi*, *le quai*, *transporteur*.
- Every word is in the [glossary](../reference/glossary.md), every status with its stamp in
  [Statuses](../reference/statuses.md).

## Logo

| | File | Use |
| --- | --- | --- |
| ![Fret icon](logo/fret-icon.svg) | `fret-icon.svg` | On a dark background |
| ![Fret icon, light](logo/fret-icon-light.svg) | `fret-icon-light.svg` | On a light background |
| ![Fret icon in one colour](logo/fret-icon-mono.svg) | `fret-icon-mono.svg` | One colour (`currentColor`), for print |
| ![Fret favicon](logo/fret-favicon.svg) | `fret-favicon.svg` | Browser tab, follows the system theme |

The logo is the **SOKTeam cube**, the same drawing as S.O.K's, sealed with a **yellow tape** that
crosses the lid and runs down the right face. S.O.K is the open box where things are sorted, Fret
the sealed box that arrives. Drawn on a 512 grid with a 40 stroke, round caps and joins. Next to it,
the name is written "Fret" in Geist, semibold. Do not recolour, stretch or outline it.

## Colours

The dark theme is the default; the light theme follows the system, or the choice made in Settings.

| | Colour | Dark | Light |
| --- | --- | --- | --- |
| <span class="swatch" style="--c:#080808"></span> <span class="swatch" style="--c:#f4f3ef"></span> | Background | `#080808` | `#F4F3EF` |
| <span class="swatch" style="--c:#121211"></span> <span class="swatch" style="--c:#ffffff"></span> | Surface | `#121211` | `#FFFFFF` |
| <span class="swatch" style="--c:#f3f2ef"></span> <span class="swatch" style="--c:#1b1b19"></span> | Text | `#F3F2EF` | `#1B1B19` |
| <span class="swatch" style="--c:#a9a7a1"></span> <span class="swatch" style="--c:#5d5c57"></span> | Muted text | `#A9A7A1` | `#5D5C57` |
| <span class="swatch" style="--c:#ffc400"></span> <span class="swatch" style="--c:#7a5d00"></span> | Accent | Signal yellow `#FFC400` | Ochre `#7A5D00`, for accent text |
| <span class="swatch" style="--c:#f4f3ec"></span> | Label paper | `#F4F3EC` | `#FFFFFF` |

- **Signal yellow** is for what you act on (the main key, the selected door, progress) and the floor
  marking; on a fill it always has dark text. Yellow text cannot be read on a light background:
  accent text uses ochre in the light theme.
- **Stamps** are ink on label paper, the same in both themes:
  <span class="stamp">Registered</span> <span class="stamp transit">In transit</span>
  <span class="stamp ok">Delivered</span> <span class="stamp warn">Missed delivery</span>
  <span class="stamp info">Customs</span> <span class="stamp err">Return to sender</span>

Text keeps a contrast of at least 4.5:1 (WCAG AA) on its background in both themes. The values live in
[`web/src/app.css`](https://github.com/SOKTeam/fret/blob/main/web/src/app.css), as CSS variables.

## Type

| Font | Use | Sample |
| --- | --- | --- |
| Geist | Titles, the interface and its text | <span class="type-sample display">4 parcels in transit.</span> |
| Geist Mono | Figures: numbers, speeds, times, paths, sizes | <span class="type-sample mono">FR-0042 · 12.4 MB/s · 14:32</span> |
| Libre Barcode 128 | The barcode of a parcel label, generated from its number | |

All three are under the SIL Open Font License.

## Writing

- Short sentences that end with a full stop. Exact figures rather than adjectives. No exclamation
  mark, no emoji.
- The user is "you" (*tu* in French, the informal address in every language, as in S.O.K).
- Use the Fret words in what users read; explain a technical term once, in brackets, when it helps:
  "the dock (download queue)".
- Statuses are written with their label: "the parcel is **held at customs**", not "the file is
  waiting".

## Earlier explorations

`docs/brand/explorations/` keeps the other universes considered before Fret was chosen (Pli, Terminus,
Brigade, Downlink, Paddock), in French. Fret's first look (asphalt, stencil capitals, IBM Plex) gave way
to the SOKTeam art direction before 1.0.
