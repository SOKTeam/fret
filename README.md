# Fret

Gestionnaire de téléchargements auto-hébergé, moderne et léger - alternative à pyLoad.
Chaque fichier voyage en colis : tu suis l'envoi du transporteur jusqu'au déballage.

- Backend : Go (binaire unique, SQLite embarqué)
- Frontend : SvelteKit (embarqué dans le binaire)
- Déploiement : Docker / binaire, interface web

> **Version 0.4 (collecte et déballage)** : liens directs, 1fichier (gratuit ou premium), AllDebrid et
> Real-Debrid, collecte Click'n'Load, déballage automatique des ZIP, RAR et 7z, avec segments, reprise,
> gabarit et suivi en direct. Feuille de route : [`docs/ROADMAP.md`](docs/ROADMAP.md).

Les comptes se branchent dans **Transporteurs** : une clé d'API par service. Avec un transitaire agréé,
les liens des hébergeurs qu'il couvre passent par lui en priorité.

## Démarrer avec Docker

```sh
docker compose up -d
```

Ouvre <http://localhost:8080> : au premier lancement, Fret te demande de choisir son mot de passe.

## Ligne de commande

```sh
fret add https://exemple.fr/fichier.iso                 # nouvel envoi
fret add -name "Série" -dir séries/doc -priority express <lien>…
cat liens.txt | fret add -                              # liens lus sur l'entrée standard
fret status                                             # état du quai
```

`fret add` et `fret status` parlent à un Fret en marche : `FRET_URL` (défaut `http://localhost:8080`)
et `FRET_TOKEN`, un jeton créé dans **Réglages › Jetons d'API**.

## Configuration

Réglages de démarrage, par variable d'environnement ou option de `fret serve` :

| Variable | Option | Défaut | Rôle |
| --- | --- | --- | --- |
| `FRET_ADDR` | `-addr` | `:8080` | Adresse de l'interface et de l'API |
| `FRET_COLLECTE_ADDR` | `-collecte-addr` | `127.0.0.1:9666` | Collecte Click'n'Load (`:9666` en Docker, `off` pour couper) |
| `FRET_DATA_DIR` | `-data-dir` | `./data` | Base SQLite et clé de chiffrement |
| `FRET_DOWNLOAD_DIR` | `-download-dir` | `./downloads` | Entrepôt par défaut |
| `FRET_AUTH` | `-auth` | `password` | `none` si un reverse proxy protège déjà Fret |
| `FRET_LOG_LEVEL` | `-log-level` | `info` | `debug`, `info`, `warn`, `error` |
| `FRET_LOG_FORMAT` | `-log-format` | `text` | `text` ou `json` |

Le reste (portes de quai, gabarit, comptes…) se règle dans l'interface.

## Développer

Prérequis : Go 1.27, Node 24, [sqlc](https://sqlc.dev), [golangci-lint](https://golangci-lint.run) 2.

```sh
make dev-api   # API sur :8080
make dev-web   # interface sur :5173, avec rechargement à chaud (dans un 2e terminal)
make test      # tests Go
make lint      # golangci-lint, svelte-check, ESLint, Prettier
make build     # binaire complet dans bin/fret
make help      # toutes les cibles
```

Documentation : [architecture](docs/ARCHITECTURE.md) · [feuille de route](docs/ROADMAP.md) ·
[direction de marque](docs/brand/DIRECTION.md).
