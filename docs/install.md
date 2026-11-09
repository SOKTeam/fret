# Installing Fret

Fret is a single binary holding the interface, the API, the collection service and the download engine.
Two ways to install it: **Docker** (recommended) or **the binary**.

## With Docker Compose

```yaml
# compose.yaml
services:
  fret:
    image: ghcr.io/laidwin/fret:latest
    container_name: fret
    restart: unless-stopped
    ports:
      - "8080:8080" # interface and API
      - "9666:9666" # Click'n'Load collection
    volumes:
      - fret-data:/data
      - fret-downloads:/downloads
    environment:
      TZ: Europe/Paris

volumes:
  fret-data:
  fret-downloads:
```

```sh
docker compose up -d
```

Open <http://localhost:8080>: on first run, Fret asks you to choose your password.

### Delivering into a host folder

The image runs without root privileges (user `65532`). To write into an existing folder, run the
container as your user, owner of the folder:

```yaml
    user: "1000:1000"
    volumes:
      - fret-data:/data
      - /srv/downloads:/downloads
```

### Updating

```sh
docker compose pull && docker compose up -d
```

Database migrations apply on their own at startup. Running transfers resume where they were.

## With the binary

Download the archive for your platform (Linux, macOS, Windows; amd64 or arm64) from the releases, then:

```sh
./fret serve -data-dir /var/lib/fret -download-dir /srv/downloads
```

Without Docker, the collection service only listens on the machine itself (`127.0.0.1:9666`). For a
systemd service:

```ini
# /etc/systemd/system/fret.service
[Unit]
Description=Fret
After=network-online.target

[Service]
User=fret
ExecStart=/usr/local/bin/fret serve -data-dir /var/lib/fret -download-dir /srv/downloads
Restart=on-failure

[Install]
WantedBy=multi-user.target
```

## Behind a reverse proxy

Live tracking uses an SSE stream (`/api/v1/events`): the proxy must not buffer it. Fret detects HTTPS
through the `X-Forwarded-Proto` header (`Secure` cookies).

**Caddy**

```
fret.example.com {
	reverse_proxy localhost:8080
}
```

**nginx**

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_buffering off;          # live SSE stream
    proxy_read_timeout 1h;
}
```

If the proxy already handles authentication (Authelia, Authentik…), you can turn Fret's off with
`FRET_AUTH=none`. Fret must then never be reachable without going through the proxy.

The collection service (port 9666) must stay reachable by the browser on Fret's machine: it is pointless
behind a public proxy.

## Backing up

All of Fret's state lives in the data folder:

| File | Content |
| --- | --- |
| `fret.db` (+ `-wal`, `-shm`) | Shipments, parcels, history, accounts, settings |
| `secret.key` | Encryption key of the accounts' API keys |

Back up both together: without `secret.key`, the saved API keys are unreadable (you then only need to
enter them again). For a consistent hot copy: `sqlite3 fret.db ".backup fret-backup.db"`.
