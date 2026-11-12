# The dock

**The dock** is Fret's main screen: everything that is waiting, moving or just arrived. It updates
live; there is nothing to refresh.

![The dock](../screenshots/dock.png)

## The band

The band at the top sums up the state of the dock:

- **DOCK OPEN** or **DOCK CLOSED**. When **Dock hours** is shown next to it, a
  [dock hours](dock-hours.md) slot is currently in force.
- The current total speed, the **gauge** (the speed limit in force) and the number of **segments per
  parcel**.
- **Close the dock** / **Open the dock**: when the dock is closed, no parcel leaves, and the parcels in
  transit go back to the dock **keeping what they already received**. They resume when the dock opens
  again.

Under the title, a summary line counts the parcels, those in transit, the free doors and the expected
time of the last arrival.

## Dock doors

Each **door** is a download slot. A busy door shows its parcel with the speed and the time left; a free
door says **waiting for a parcel**. The number of doors is set in [Settings](settings.md#dock-doors)
(3 by default, up to 20).

Some carriers also limit how many parcels they accept at once **without a subscription**: one at a
time for free 1fichier and MEGA, for instance. Their other parcels wait for their turn without
blocking the rest of the dock. A forwarder or a premium account that covers the carrier lifts this
limit. See [Carriers and forwarders](carriers.md#doors-per-carrier).

## The columns

Parcels are sorted into five columns, following their journey:

| Column | Parcels |
| --- | --- |
| **At the dock** | Waiting for a door, held at the dock, or waiting for a new attempt after a missed delivery |
| **In transit** | Picked up, held at customs, downloading, inspected or being unpacked |
| **Delivered** | Arrived in the warehouse |
| **Unpacked** | Delivered archives whose content has been extracted |
| **Returns** | Dead links (return to sender), damaged parcels, and links already in the warehouse |

Each column shows up to 30 parcels, then "… and N more". Every parcel's status is explained in
[Statuses](../reference/statuses.md).

Click a parcel to open its page, with its actions and its tracking history: see
[Parcels and shipments](parcels.md).

## In what order parcels leave

When a door frees up, the dock picks the next parcel:

1. by **priority** of its shipment: **Express** first, then **Standard**, then **Overnight**;
2. then by the **position of the shipment** at the dock (the oldest first, unless you used
   **Move to the front**);
3. then in the order of the links within the shipment.

**Overnight** shipments only leave during a night slot of the [dock hours](dock-hours.md). Without any
night slot defined, "Overnight" simply means "after all the others".

## Collected shipments

Shipments received from a website or a browser extension by [collection](collection.md) arrive
**held**, with a banner at the top of the dock: **Ship** sends them off, **Refuse** deletes them. This
protects your dock from any web page that would send links on its own.

## Storing delivered shipments

When shipments have all their parcels delivered, a button **Store N delivered shipments** moves them to
the [warehouse](warehouse.md) at once. Otherwise they leave on their own after the delay chosen in
[Settings](settings.md#warehouse) (24 hours by default). The dock thus only shows what is still moving.

## Connection indicator

The interface receives the changes from the server through a live stream. If the connection is lost
(the server restarts, the network drops), the indicator shows **Connection lost**, then
**Connecting…**, and the dock reloads itself once the connection is back.
