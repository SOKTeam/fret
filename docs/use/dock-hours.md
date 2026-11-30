# Dock hours

**Dock hours** are weekly time slots that change how the dock runs: close it during the day, slow it
down in the evening, or let the **Overnight** shipments leave at night. They are edited in
**Settings › Dock hours**.

## Slots

Each slot has:

| Field | Value |
| --- | --- |
| **Days** | One or more days of the week |
| **From**, **To** | Times, as `HH:MM` |
| **Action** | **Night slot**, **Limit the gauge** or **Close the dock** |

A slot that ends **before** it starts runs past midnight: `22:00 → 06:00` on Monday covers Monday night
until Tuesday 6:00. A slot whose start and end are equal lasts 24 hours.

Times are in the **time zone of the server**, set with `TZ` (for instance `TZ=Europe/Paris`). The
Docker image carries the time zone data: setting `TZ` is enough.

## Actions

| Action | During the slot |
| --- | --- |
| **Night slot** | The **Overnight** shipments may leave. |
| **Limit the gauge** | The speed of the dock is limited to the slot's value, in MB/s (at least 64 kB/s). |
| **Close the dock** | No parcel leaves; the parcels in transit go back to the dock with their progress. |

When several slots apply at the same time, they add up: a closing always wins, and of several gauges
(including the one set in [Settings](settings.md#gauge)), the **lowest** applies.

### The Overnight priority

- When **at least one night slot** exists, Overnight shipments only leave during a night slot.
- When **no night slot** exists, "Overnight" simply means "after every other shipment".

## Editing

Each slot is a line: its days (click a letter to add or remove a day), its start and end times, its
action. The week is drawn on the right of the screen as a **live preview**: each slot is a band on its
days, coloured by action. Changes are shown there at once but only apply after **Save the hours**;
until then, the section says **not saved**. A week holds up to 50 slots.

On the dock, the line above the title shows **DOCK HOURS** while a slot is in force, with the gauge and
the open or closed state it imposes.

## Examples

| Goal | Slot |
| --- | --- |
| Keep the bandwidth free during work hours | Monday to Friday, 08:00 → 19:00, **Limit the gauge** to 2 MB/s |
| Download big shipments only at night | Every day, 01:00 → 07:00, **Night slot**, and ship them as **Overnight** |
| No download on Sunday | Sunday, 00:00 → 00:00, **Close the dock** |
