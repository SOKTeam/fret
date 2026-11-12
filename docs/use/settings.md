# Settings

Everything that changes how Fret runs day to day is set in **Settings** and applies **at once**,
without restarting. The few startup options (addresses, folders, authentication mode) are environment
variables: see [Configuration](../operate/configuration.md).

## Gauge

The **gauge** is the maximum total speed of the dock, shared by every transfer. Pick a preset (20, 40,
80 or 120 MB/s), **no limit**, or type any other value in **other**. The lowest accepted value is
64 kB/s. Changing the gauge slows down or speeds up the running transfers right away.

[Dock hours](dock-hours.md) can lower the gauge during some slots.

## Dock doors

- **Dock doors**: how many parcels travel at the same time, 1 to 12 in the interface (the API accepts up
  to 20). Default: 3.
- **Segments per parcel**: how many parallel connections a large parcel may use, 1 to 16. Default: 4.
  A service may allow fewer (free 1fichier and free Pixeldrain accept a single one; Real-Debrid states
  its own maximum),
  and small files use fewer segments (each segment is at least 8 MiB).
- **Dock open**: when off, no parcel leaves and the parcels in transit go back to the dock with their
  progress. Same as **Close the dock** on the dock's band.

## Dock hours

Weekly slots to close the dock, limit the gauge or open the night slot of the **Overnight** shipments.
See [Dock hours](dock-hours.md).

## Warehouse

**Store delivered shipments**: how long a fully delivered shipment stays on the dock before moving to
the [warehouse](warehouse.md) register: 1 hour, 6 hours, 1 day (default), 3 days, 7 days, or **Never**
(only when you click **Store**).

## Collection and unpacking

- **Collection (Click'n'Load)**: receive links from websites and browser extensions. The address Fret
  listens on is shown here. See [Collection](collection.md).
- **Confirm collected shipments**: collected shipments wait for your confirmation on the dock (on by
  default).
- **Automatic unpacking**: unpack ZIP, RAR and 7z archives as soon as they are complete (on by default).
- **Discard the boxes**: delete the archives after a successful unpacking (off by default).
- **Saved passwords**: one per line, up to 50; tried in order after the password of the shipment. See
  [Unpacking](unpacking.md#passwords).

## Appearance

These choices are kept **in this browser** only:

- **Theme**: **Night dock** (dark), **Day dock** (light), or **Auto** to follow the system.
- **Language**: English or Français. By default, the language of the browser, otherwise English.

## Dock access

**Change password**: type the current password and the new one (at least 8 characters). Every session
is closed, this one included: every device has to sign in again. API tokens keep working.

When Fret runs with `FRET_AUTH=none`, this section only reminds you that your reverse proxy must protect
it.

## API tokens

Tokens let the [command line](command-line.md) and your scripts use the API without a browser session.

1. Give the token a name (`NAS CLI`) and click **Create**.
2. **Copy** it at once: it is shown **only once**.
3. Use it in the `Authorization: Bearer <token>` header, or in `FRET_TOKEN` for the command line.

The list shows the start of each token, when it was created and when it was last used. **Revoke**
removes a token; scripts using it lose access immediately.

## About

The version of Fret, and the access mode: **Password**, or **None (reverse proxy)**.
