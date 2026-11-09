# Configuring Fret

Two levels: **startup settings** (environment variables or `fret serve` options), and **everything
else**, editable at runtime in the interface.

## Startup settings

| Variable | Option | Default | Purpose |
| --- | --- | --- | --- |
| `FRET_ADDR` | `-addr` | `:8080` | Address of the interface and the API |
| `FRET_COLLECT_ADDR` | `-collect-addr` | `127.0.0.1:9666` | Click'n'Load collection; `:9666` in the Docker image, `off` to turn it off |
| `FRET_DATA_DIR` | `-data-dir` | `./data` | SQLite database and encryption key |
| `FRET_DOWNLOAD_DIR` | `-download-dir` | `./downloads` | Warehouse: root of every download |
| `FRET_AUTH` | `-auth` | `password` | `none` if a reverse proxy already authenticates |
| `FRET_LOG_LEVEL` | `-log-level` | `info` | `debug`, `info`, `warn`, `error` |
| `FRET_LOG_FORMAT` | `-log-format` | `text` | `text` or `json` |
| `TZ` | | system time | Time zone of the dock hours (e.g. `Europe/Paris`) |

An option passed to `fret serve` wins over the environment variable.

## In the interface

### Settings › Dock

- **Dock doors**: number of parcels carried at the same time (1 to 20).
- **Gauge**: maximum speed for the whole dock; 0 = unlimited.
- **Segments per parcel**: parallel connections for a large file (1 to 16). A service may impose fewer
  (Real-Debrid states its maximum, free 1fichier accepts only one).
- **Dock open / closed**: when closed, nothing leaves and running transfers go back to the dock with
  their progress.

### Settings › Warehouse

- **Store delivered shipments**: after this delay since its last parcel (1 hour to 7 days, 24 hours by
  default), a shipment whose parcels are all delivered leaves the dock for the warehouse. **Never** keeps
  it on the dock until **Store** is used (on the dock or the parcel page). A shipment with a return to
  sender or a damaged parcel stays on the dock.

### Dock hours

Windows repeated every week, in server time (`TZ`). A window ending before its start runs past midnight
(22:00 → 06:00).

| Action | Effect during the window |
| --- | --- |
| Night slot | Shipments with **Overnight** priority may leave. Without any slot defined, "Overnight" only means "after all the others". |
| Limit the gauge | Reduced maximum speed (the strictest wins) |
| Close the dock | No departure; running transfers go back to the dock |

### Carriers

One account per service, checked when added, then every 12 hours:

| Service | Account | Where to find it |
| --- | --- | --- |
| AllDebrid | API key | alldebrid.com › your account › API keys |
| Real-Debrid | API token | real-debrid.com/apitoken |
| 1fichier | API key | account settings (subscribers); without a key, free mode |
| Rapidgator | user name and password | your Rapidgator login; without an account, links wait for a forwarder |
| Pixeldrain | API key (optional) | pixeldrain.com/user/api_keys; without a key, free mode |

MEGA, Google Drive, Dropbox, MediaFire and WeTransfer need no account: public links only.

For each parcel, Fret tries in order: an approved forwarder that supports the hoster, the carrier's
premium account, its free mode, then the direct link.

### Collection and unpacking

- **Collection**: receives links from Click'n'Load compatible websites and extensions. By default, each
  collected shipment waits for confirmation (banner on the dock): any web page you visit can send some.
- **Unpacking**: ZIP, RAR (including RAR5 and volumes), 7z (including `.001` volumes) as soon as every
  volume is delivered. Passwords tried: the shipment's, then the saved list. The **Discard the boxes**
  option deletes archives after a successful unpacking. Encrypted ZIP files are not supported.

### API tokens

For the command line and scripts (`Authorization: Bearer <token>`). A token is shown only once, when it
is created.

```sh
export FRET_URL=http://nas:8080 FRET_TOKEN=fret_…
fret add -dir series/doc -priority express https://1fichier.com/?abcd
fret status
```

### Language and theme

English or French (browser language by default, English otherwise); night dock, day dock or following the
system. Preferences are specific to each browser.
