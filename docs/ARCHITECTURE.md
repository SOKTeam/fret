# Architecture - Fret

> v1 du 2026-11-07.

## Vue d'ensemble

Fret est **un seul binaire Go** qui contient tout : le moteur de téléchargement, l'API, l'interface
SvelteKit (compilée en statique et embarquée avec `embed`) et la CLI.

```text
                ┌──────────────────────────── fret (binaire) ────────────────────────────┐
 Navigateur ───▶│ HTTP :8080  ── API REST /api/v1 ── SSE /api/v1/events ── UI statique   │
 CLI fret add ─▶│                     │                                                  │
 Extension CnL ▶│ HTTP :9666 (Collecte)│                                                  │
                │                     ▼                                                  │
                │   Service (envois, colis, comptes, réglages)                           │
                │        │                    ▲ événements (bus interne)                  │
                │        ▼                    │                                          │
                │   Le quai (ordonnanceur) ──▶ Portes de quai (workers)                   │
                │        │                        │                                      │
                │        ▼                        ▼                                      │
                │   Plugins : transporteurs, transitaires, crawlers     Téléchargeur HTTP │
                │                                                  (segments, reprise)   │
                │   Pipeline après livraison : contrôle à réception → déballage            │
                │                                                                        │
                │   Stockage : SQLite (données/état)   ·   Entrepôt : disque (fichiers)   │
                └────────────────────────────────────────────────────────────────────────┘
```

## Choix techniques

| Sujet | Choix | Pourquoi |
| --- | --- | --- |
| Langage | Go ≥ 1.27 | Binaire unique, concurrence native, image Docker minuscule |
| Routeur HTTP | `net/http` (routage par motifs de Go 1.22) | Pas de dépendance, suffisant pour une API REST |
| Temps réel | **SSE** (Server-Sent Events) | Flux serveur → client uniquement, natif navigateur, reconnexion automatique, plus simple que WebSocket |
| Base | **SQLite** via `modernc.org/sqlite` (pur Go, sans CGO) | Fichier unique, sauvegarde facile, compilation croisée sans souci |
| Accès SQL | `sqlc` (SQL écrit à la main → code Go typé) + migrations embarquées | Pas d'ORM, requêtes lisibles |
| Frontend | SvelteKit 3 + Svelte 5, `adapter-static`, TypeScript | Embarqué dans le binaire, coque SPA `200.html` |
| Logs | `log/slog` (texte ou JSON) | Bibliothèque standard |
| CLI | `fret serve`, `fret add <url>…`, `fret status` | Même binaire ; la CLI appelle l'API locale |

## Organisation du dépôt

```text
cmd/fret/              point d'entrée (serve, add, status, version)
internal/
  app/                 assemblage des composants, cycle de vie
  config/              configuration de démarrage (flags + variables FRET_*)
  store/               SQLite : migrations, requêtes sqlc
  core/                modèle de domaine : Envoi, Colis, Statut, événements
  queue/               le quai : ordonnanceur, priorités, portes de quai, gabarit, reprise
  transfer/            téléchargeur HTTP : segments, reprise, limitation de débit
  plugin/              interfaces + registre
    hosters/           transporteurs (1fichier, …)
    debrid/            transitaires (AllDebrid, Real-Debrid)
    crawlers/          dossiers et pages de liens
  clicknload/          collecte : serveur Click'n'Load (:9666)
  postprocess/         contrôle à réception, déballage
  api/                 handlers REST + SSE, middlewares, service de l'interface
  auth/                mot de passe (argon2id), sessions, jetons d'API
  secret/              clé locale data/secret.key, chiffrement AES-256-GCM
  events/              bus d'événements interne (pub/sub)
web/                   SvelteKit (build → web/build, embarqué)
docs/
```

## Modèle de données

```text
Envoi (package)          1 ─── n   Colis (file)          1 ─── n   Segment
  id, nom, entrepôt                  id (FR-0042), url,               index, début, fin, reçu
  priorité, mot de passe             nom, taille, transporteur,
  créé_le                            statut, erreur, checksum,
                                     url_résolue, tentatives
                                           │
                                           1 ─── n   Suivi (event) : horodatage, statut, message

Compte (account) : type (transporteur/transitaire), plugin, identifiants chiffrés, état, quota, expiration
Réglage (setting) : clé/valeur JSON
```

- Le numéro `FR-0042` est un identifiant séquentiel affichable ; la clé interne reste un entier.
- L'historique de suivi (« Pris en charge 14:02 → En transit 14:03… ») est stocké, pas reconstruit.
- Les identifiants des comptes sont chiffrés au repos avec une clé générée au premier démarrage
  (`data/secret.key`).

## Cycle de vie d'un colis

```text
queued ──▶ resolving ──▶ downloading ──▶ verifying ──▶ extracting ──▶ finished
  ▲  (À quai)  │ (Transitaire)   │ (En transit)  (Contrôle)   (Déballage)    (Livré)
  │            ├──▶ waiting (En douane : attente imposée par le transporteur)
  │            └──▶ offline (Retour expéditeur)
  └── retrying (Avis de passage, backoff exponentiel) ◀── erreur réseau / 5xx
      paused (Bloqué) · corrupted (Endommagé) · duplicate (Déjà reçu)
```

Les statuts techniques sont ceux de `docs/brand/DIRECTION.md`. Une machine à états dans `core`
refuse toute transition non prévue.

## Le quai (ordonnanceur)

- Une boucle unique prend les colis `queued` par priorité de l'envoi (Express > Standard > De nuit),
  puis par position de l'envoi au quai, puis par ordre dans l'envoi.
- **Portes de quai** : nombre global de transferts simultanés (1 à 20, défaut 3) ; limite par transporteur
  au jalon 3 (ex. 1fichier gratuit = 1).
- **Horaires du quai** (1.0) : plages où le quai est ouvert et gabarit par plage ; d'ici là, « De nuit »
  part simplement après tous les autres envois.
- **Gabarit** : limiteur à jetons (`golang.org/x/time/rate`) partagé entre tous les transferts, modifiable à chaud.
- **Quai fermé** : plus aucun départ ; les colis en transit repassent `queued` en gardant leur progression.
- **Échecs** : réseau, 5xx ou 429 → `retrying` (avis de passage) avec délai doublé à chaque essai
  (10 s, 20 s, 40 s… plafonné à 10 min), puis `paused` après 5 tentatives ; 404, 410, 403… → `offline`.
- **Doublons** : un lien déjà au quai ou livré, ou un nom déjà présent (ou en transit) dans le dossier
  de destination → `duplicate`. Un fichier existant de l'entrepôt n'est jamais écrasé.
- **Entrepôt** : chaque envoi a un sous-dossier relatif ; noms de fichiers nettoyés (séparateurs,
  caractères de contrôle, noms réservés), `..` et chemins absolus refusés.
- Au redémarrage, les colis `resolving`, `waiting` et `downloading` repassent `queued` et reprennent là où ils étaient.
- **Événements SSE** : `package.updated`, `package.removed`, `file.updated`, `file.removed`, `queue.state`,
  `queue.reordered` et `progress` (progression groupée de tous les transferts, 4 fois par seconde).

## Téléchargeur HTTP

- Requête `GET Range: bytes=0-0` pour connaître taille, nom proposé et support des plages.
- Si plages supportées : découpage en N segments (réglable, défaut 4) d'au moins 8 Mio chacun, sinon flux unique.
- Un segment muet pendant 60 s est interrompu et relancé ; un serveur qui ignore une plage en reprise
  fait repartir le colis de zéro plutôt que de corrompre le fichier.
- Écriture dans `nom.ext.fret` (fichier préalloué) ; progression des segments sauvegardée en base
  toutes les quelques secondes → reprise exacte après crash.
- Renommage atomique à la fin, puis contrôle à réception (taille + hash si le transporteur le fournit).

## Plugins

Compilés dans le binaire, inscrits au démarrage dans un registre (`internal/plugin`).

```go
type Hoster interface {             // transporteur
    Name() string; Title() string; Domains() []string
    Match(u *url.URL) bool
    FreeSlots() int                                   // portes sans abonnement (1fichier : 1)
    Check(ctx, link) (FileInfo, error)                // nom, poids, disponibilité (bordereau)
    Resolve(ctx, link, password, acc *Account) (Delivery, error) // acc nil = mode gratuit
    AccountInfo(ctx, acc) (AccountStatus, error)
}

type Debrid interface {             // transitaire
    Name() string; Title() string
    Hosts(ctx, acc) ([]string, error)                 // domaines pris en charge (cache 6 h)
    Unrestrict(ctx, link, password, acc) (Delivery, error)
    AccountInfo(ctx, acc) (AccountStatus, error)      // Agréé, échéance, points
}
```

Les erreurs sont classées (`plugin.ErrorKind`) : temporaire, lien mort, attente imposée (douane),
clé refusée, quota atteint, non pris en charge, mot de passe, réservé aux abonnés.

**Chaîne de résolution** (`internal/carriers`), pour chaque départ :

1. transitaires agréés qui prennent en charge le domaine, dans l'ordre ; une clé refusée marque le compte
   « Refusé », un quota atteint met le compte de côté une heure, puis on passe au suivant ;
2. compte premium du transporteur ; s'il est refusé, repli sur le mode gratuit ;
3. mode gratuit du transporteur (attente imposée → `waiting`, « Retenu en douane ») ;
4. lien direct. Un lien sans plugin qui renvoie une page HTML est bloqué plutôt que téléchargé.

**Portes par transporteur** : sans transitaire ni compte premium qui le couvre, un transporteur est
limité à `FreeSlots()` colis à la fois ; ses autres colis attendent sans bloquer le reste du quai.

**Comptes** (`internal/accounts`) : clé d'API chiffrée (AES-256-GCM, `data/secret.key`), jamais renvoyée
par l'API (seulement ses 4 derniers caractères) ; vérifiés à l'ajout, puis toutes les 12 h.

v1 :

| Plugin | Type | Source de référence |
| --- | --- | --- |
| AllDebrid | transitaire | docs.alldebrid.com (API v4, `Authorization: Bearer`) |
| Real-Debrid | transitaire | api.real-debrid.com (REST 1.0, codes d'erreur numériques) |
| 1fichier | transporteur | API `api.1fichier.com/v1` (premium, comme rclone) ; page gratuite analysée comme pyLoad |

## Collecte (Click'n'Load)

- Serveur à part (`internal/clicknload`) : `GET /jdcheck.js`, `POST /flash/add`, `POST /flash/addcrypted2`.
- `addcrypted2` : la clé AES-128 est extraite de la fonction `jk` par expression régulière (aucun moteur JS),
  vecteur d'initialisation = clé (imposé par le protocole), liens séparés par des retours à la ligne.
- Nom de l'envoi : paramètre `package`, sinon « Collecte depuis <site> » ; premier mot de passe de `passwords`.
- **Confirmation** (par défaut) : n'importe quelle page web visitée peut envoyer des liens, donc l'envoi
  arrive « bloqué » avec un bandeau Expédier / Refuser sur le quai.
- Adresse : `127.0.0.1:9666` par défaut (binaire), `:9666` dans l'image Docker, `FRET_COLLECTE_ADDR=off`
  pour couper. Port déjà pris (JDownloader, pyLoad) : Fret démarre sans la collecte.

## Contrôle à réception

- Poids : la taille reçue doit égaler celle annoncée, sinon `corrupted` (Colis endommagé).
- Empreinte (hash) : aucun des services de la v1 n'en fournit pour un lien débridé ou gratuit ; la colonne
  `files.checksum` est prête pour un transporteur qui en donnerait.

## Déballage

- Formats : ZIP (non chiffré), RAR (dont RAR5, multi-volumes `.partN.rar` et `.rar/.r00`), 7z (dont `.7z.001`).
  Bibliothèques pur Go : `archive/zip`, `github.com/nwaples/rardecode/v2`, `github.com/bodgit/sevenzip`.
- Déclenché quand tous les volumes d'une archive sont livrés ; une archive à la fois, à côté des transferts.
- Mots de passe essayés : celui de l'envoi, puis la liste enregistrée dans les réglages, puis aucun.
- Sécurité : extraction dans un dossier temporaire puis déplacement ; chemins absolus et `..` refusés
  (« zip slip »), liens symboliques ignorés, aucun fichier existant écrasé (suffixe « (2) »).
- Échec : mot de passe ou volume manquant → le colis reste « Livré » avec le motif et un formulaire pour
  relancer ; archive endommagée → `corrupted`. Option « Jeter les cartons » après un déballage réussi.

## API

- REST JSON sous `/api/v1` : `/packages`, `/files`, `/accounts`, `/settings`, `/queue` (pause/reprise).
- **Toutes les URL sont en anglais**, API comme interface (`/login`, `/setup`, `/settings`…) ;
  le lexique Fret ne vit que dans les textes affichés.
- `GET /api/v1/events` (SSE) : progression, changements de statut, état du quai ; envoi groupé ~4 fois/s.
- Spécification OpenAPI écrite à la main dans `docs/api/openapi.yaml`, types TypeScript générés pour le front.

## Authentification

- Un seul utilisateur, mot de passe défini au premier lancement (assistant d'accueil), stocké en argon2id.
- Session par cookie `HttpOnly` + jetons d'API pour la CLI et les scripts.
- Option `FRET_AUTH=none` pour qui protège déjà Fret derrière un reverse proxy.
- Multi-utilisateurs : hors v1.

## Configuration

- **Démarrage** (flags ou variables `FRET_*`) : adresse d'écoute, port de collecte, dossier de données,
  entrepôt par défaut, niveau de logs.
- **Tout le reste** (portes de quai, gabarit, horaires, comptes) : en base, modifiable depuis l'interface.

## Docker

- Build multi-étapes (node → go) → image finale `distroless/static` non root (~15 Mo).
- Volumes : `/data` (base, clé, logs) et `/downloads` (entrepôt).
- Ports : `8080` (interface) et `9666` (collecte).
- Utilisateur : `nonroot` (uid 65532) par défaut ; pour écrire dans un dossier de l'hôte,
  lancer le conteneur avec `user: "1000:1000"` (l'image sans shell ne gère pas `PUID`/`PGID`).
- Healthcheck : `fret healthcheck` (pas de `curl` dans l'image).
- Image : `ghcr.io/laidwin/fret`, multi-arch amd64/arm64.

## Interface et langues

- Le **code** utilise les termes techniques anglais (`Package`, `File`, `Hoster`, `Debrid`, `Queue`) ;
  le **lexique Fret** n'apparaît que dans l'interface, via les fichiers de traduction.
- i18n : FR par défaut, EN (lexique transposé : parcel, shipment, carrier, forwarder, dock…).
- Les tokens de `docs/brand/tokens.css` deviennent la base de `web/src/app.css`.

## Hors v1

Torrent, captchas, multi-utilisateurs, plugins chargés à chaud, notifications externes, application mobile.
