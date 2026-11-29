# Brand

Fret's identity in one page: the idea behind it, the logo, the colours and the type. Use it when you
change the interface, write documentation or make anything that speaks for Fret.

## The idea

**The metaphor is the vocabulary.** From the name to the smallest label, everything speaks logistics:
each file travels as a parcel, and its shipment is tracked until it is unpacked. *Fret* is French for
freight.

- The interface says **parcel**, **shipment**, **dock**, **carrier**, never "file", "package",
  "queue" or "hoster". The code and the API keep the technical words.
- The same metaphor holds in English and in French: *colis*, *envoi*, *le quai*, *transporteur*.
- Every word is in the [glossary](../reference/glossary.md), every status with its stamp in
  [Statuses](../reference/statuses.md).

The look follows a loading dock at night: asphalt, chalk marks, a signal yellow for what you can act
on, parcels on label paper, rubber stamps for their status.

## Logo

| | File | Use |
| --- | --- | --- |
| ![Fret icon](logo/fret-icon.svg) | `fret-icon.svg` | The reference icon: yellow plate, stencil F, barcode |
| ![Fret icon on yellow](logo/fret-icon-inverse.svg) | `fret-icon-inverse.svg` | On a yellow background |
| ![Fret icon in one colour](logo/fret-icon-mono.svg) | `fret-icon-mono.svg` | Print, one colour |
| ![Fret favicon](logo/fret-favicon.svg) | `fret-favicon.svg` | 16 px, simplified |

![Fret logotype](logo/fret-logotype.svg)

`fret-logotype.svg`: the icon and "FRET" in Big Shoulders Stencil 900, for headers and covers.

The icon is drawn on a 64 grid: radius 6, stencil bridges of 3, and a 7-bar barcode aligned with the
foot of the stem. Do not recolour, stretch or outline it.

## Colours

Fret has two themes, **Night dock** (dark, the default) and **Day dock** (light).

| | Colour | Night dock | Day dock |
| --- | --- | --- | --- |
| <span class="swatch" style="--c:#111213"></span> <span class="swatch" style="--c:#ebebe6"></span> | Background | Asphalt `#111213` | Slab `#EBEBE6` |
| <span class="swatch" style="--c:#18191b"></span> <span class="swatch" style="--c:#ffffff"></span> | Surface | Bitumen `#18191B` | White cardboard `#FFFFFF` |
| <span class="swatch" style="--c:#efeee8"></span> <span class="swatch" style="--c:#111213"></span> | Text | Chalk `#EFEEE8` | Asphalt `#111213` |
| <span class="swatch" style="--c:#a3a199"></span> <span class="swatch" style="--c:#55544f"></span> | Secondary text | Concrete `#A3A199` | Concrete `#55544F` |
| <span class="swatch" style="--c:#ffc400"></span> <span class="swatch" style="--c:#7a5d00"></span> | Accent | Signal yellow `#FFC400` | Ochre `#7A5D00`, for accent text |
| <span class="swatch" style="--c:#f4f3ec"></span> | Label | Label paper `#F4F3EC` | Label paper `#F4F3EC` |

- **Signal yellow** marks what you can act on, and only as a **background with asphalt text**: on
  light surfaces, yellow text is unreadable. Accent text uses ochre in the day theme.
- **Label paper** is the same in both themes: every parcel is shown on a label.
- **Stamps** have their own colours: <span class="stamp ok">Delivered</span> green,
  <span class="stamp err">Return to sender</span> red, <span class="stamp info">Customs</span> blue,
  <span class="stamp warn">Missed delivery</span> orange, <span class="stamp transit">In transit</span>
  yellow.

Text keeps a contrast of at least 4.5:1 (WCAG AA) on its background in both themes. The values live in
[`tokens.css`](https://github.com/SOKTeam/fret/blob/main/docs/brand/tokens.css), the source of the
interface's `web/src/app.css`.

## Type

| Font | Use | Sample |
| --- | --- | --- |
| Big Shoulders Stencil Display | Titles, stamps, capitals | <span class="type-sample heading">The dock</span> |
| IBM Plex Sans Condensed | The interface and its text | <span class="type-sample body">Parcel delivered to the warehouse</span> |
| IBM Plex Mono | Numbers, speeds, times, paths | <span class="type-sample mono">FR-0042 · 12.4 MB/s · 14:32</span> |
| Libre Barcode 128 | The barcode of a parcel label, generated from its number | |

All four are under the SIL Open Font License.

## Writing

- Use the Fret words in what users read; explain a technical term once, in brackets, when it helps:
  "the dock (download queue)".
- Short sentences, active voice, the user as "you".
- Statuses are written with their label: "the parcel is **held at customs**", not "the file is
  waiting".

## Reference files

The identity lives in this folder of the repository:

| File | Content |
| --- | --- |
| `docs/brand/logo/` | The SVG logos above |
| `docs/brand/tokens.css` | Colours, type and shapes as CSS variables |
| `docs/brand/identity.html` | The full visual reference: logo, colours, type, statuses, components and the main screens. Open it in a browser from a copy of the repository. |
| `docs/brand/explorations/` | The other universes considered before Fret was chosen (Pli, Terminus, Brigade, Downlink, Paddock), in French |
