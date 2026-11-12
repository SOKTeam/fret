# The warehouse

The **warehouse** is two things:

- on disk, your **download folder** (`/downloads` in Docker, set with `FRET_DOWNLOAD_DIR`), where every
  parcel is delivered;
- in the interface, the **Warehouse** screen: the **register** of the shipments that have arrived, and
  the **stock** of the disk.

The dock keeps what is moving; the warehouse keeps what has arrived.

## Where files go

Each shipment is delivered into its **warehouse folder**, chosen in [New shipment](new-shipment.md)
(`series/doc` gives `/downloads/series/doc/`), or at the root of the warehouse. A
[folder link](new-shipment.md#folder-links-consignments) rebuilds its own tree inside it.

File names are cleaned before writing: path separators, control characters and names reserved by
Windows are replaced, and very long names are shortened. A file being downloaded carries the
`.fret` extension until it is delivered, then takes its final name. An existing file is **never
overwritten**: the parcel is marked **Already in the warehouse** instead.

## Storing shipments

A shipment is **stored** (it leaves the dock for the register) when **all** its parcels are delivered,
or already in the warehouse:

- automatically, after the delay set in [Settings › Warehouse](settings.md#warehouse): **24 hours**
  after its last parcel by default; choices go from 1 hour to 7 days, or **Never**;
- at once, with **Store N delivered shipments** on the dock, or **Store in the warehouse** on the page
  of one of its parcels.

A shipment with a return to sender or a damaged parcel stays on the dock, so that you see it.

Storing changes nothing on disk: it only moves the shipment from one screen to the other.

## The register

Stored shipments are listed from the most recent, 20 at a time (**Show N more** for the next ones).

- **Search the register**: a word of a shipment name, a parcel name or a link; or a parcel number such
  as `FR-0042`.
- **Carrier**: only the shipments that hold a parcel from this carrier.
- **Stored**: in the last 7 days, 30 days, or all.

Each shipment shows its weight, its number of parcels, its folder and its storing date. **Parcels**
opens the list of its parcels, with the folder tree of a consignment.

### Actions

| Action | Effect |
| --- | --- |
| **Unpack again** | Shown when archives of the shipment were not unpacked. Takes an optional password. |
| **Remove from the register** | Forgets the shipment. **Its files stay in the warehouse.** |
| **Delete the files** | Deletes the shipment **and its files**, see below. Asks for confirmation; it cannot be undone. |

**Delete the files** removes:

- every delivered file of the shipment;
- everything their unpacking placed in the warehouse;
- the folders left empty, the shipment folder included, but never the warehouse root.

It never touches a parcel **Already in the warehouse**: that file belongs to another shipment.

## The stock

The top of the screen sums up the warehouse:

| Tile | Shows |
| --- | --- |
| **Warehouse disk** | Free space and total size of the disk that holds the download folder |
| **In stock** | Stored shipments and their total weight |
| **This week** | Parcels delivered in the last 7 days and their weight |
| **Heaviest folders** | The 8 warehouse folders holding the most delivered data |

## Files you move yourself

Fret does not watch the folder. If you move or delete files by hand, the register still lists their
shipment; **Remove from the register** cleans it up.

As long as a shipment is in the register, its links count as delivered: sending one of them again gives
a parcel **Already in the warehouse**. To download a link again, remove its shipment from the register
first (and delete or rename the old file if it is still there).
