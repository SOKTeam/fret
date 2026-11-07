# Roadmap - Fret

> v1 du 2026-11-07. Référence technique : [`ARCHITECTURE.md`](ARCHITECTURE.md).

Chaque jalon produit une version **utilisable** et se termine par une démo concrète.
Les jalons sont faits dans l'ordre ; à l'intérieur d'un jalon, l'ordre des tâches est indicatif.

| Jalon | Version | En une phrase |
| --- | --- | --- |
| 1. Socle | 0.1 | Le binaire démarre, sert une interface vide et une API, en local et en Docker |
| 2. Le quai | 0.2 | On colle des liens directs, ils se téléchargent avec reprise et suivi en direct |
| 3. Transporteurs | 0.3 | 1fichier, AllDebrid et Real-Debrid fonctionnent |
| 4. Collecte et déballage | 0.4 | Click'n'Load, contrôle à réception et extraction d'archives |
| 5. Finition | 1.0 | Écrans complets, FR/EN, documentation, première version publique |

---

## 1. Socle - 0.1

**Objectif** : poser toute la tuyauterie une fois pour toutes, sans encore télécharger.

- Dépôt : module Go `github.com/laidwin/fret`, arborescence de `ARCHITECTURE.md`, `Makefile`
  (`dev`, `build`, `test`, `lint`), golangci-lint, Prettier/ESLint côté web.
- `cmd/fret` : commandes `serve` et `version` ; configuration par flags et variables `FRET_*`.
- `store` : SQLite (mode WAL), migrations embarquées, sqlc ; tables envois, colis, segments, suivi,
  comptes, réglages.
- `core` : types de domaine, statuts, machine à états (testée).
- `events` : bus interne ; `api` : routeur, `/api/v1/health`, flux SSE, gestion d'erreurs JSON.
- Authentification : assistant de premier lancement (mot de passe), session par cookie, jetons d'API,
  `FRET_AUTH=none`.
- `web` : SvelteKit statique embarqué, tokens de `docs/brand/tokens.css` dans `app.css`, polices,
  coque de l'appli (navigation, thèmes Quai de nuit / Quai de jour), écran « Quai vide ».
- Docker : Dockerfile multi-étapes, image `distroless`, `compose.yaml` d'exemple.
- CI GitHub Actions : tests Go, lint, build web, build de l'image.

**Démo** : `docker compose up` → page de connexion → premier mot de passe → quai vide aux couleurs de Fret.

## 2. Le quai - 0.2

**Objectif** : le cœur du produit, avec des liens HTTP directs.

- `transfer` : sonde de taille et de support des plages, téléchargement segmenté, fichier `.fret` préalloué,
  sauvegarde de progression, reprise après arrêt ou crash, renommage atomique.
- Nouvelles tentatives (Avis de passage) avec backoff ; détection de lien mort (Retour expéditeur).
- `quai` : ordonnanceur, priorités Express / Standard / De nuit, portes de quai (globales),
  pause/reprise globale et par colis, gabarit (limite de débit), reprise au redémarrage.
- Détection des doublons (Déjà en entrepôt), nom de fichier sûr, choix de l'entrepôt par envoi.
- API : créer un envoi depuis une liste de liens, lister, réordonner, mettre en pause, supprimer.
- Interface : écran **Nouvel envoi** (bordereau simple), écran **Le quai** (portes + colonnes), progression
  en direct par SSE, écran **Détail du colis** (segments, historique de suivi).
- CLI : `fret add <url>…`, `fret status`.

**Démo** : coller 5 liens directs, couper le conteneur en plein transfert, relancer → tout reprend et finit **Livré**.

## 3. Transporteurs et transitaires - 0.3

**Objectif** : les vrais usages, au-delà des liens directs.

- `plugin` : interfaces Hoster / Debrid / Crawler, registre, chaîne de résolution
  (crawler → transitaire → transporteur → HTTP direct).
- Comptes : stockage chiffré, vérification (Agréé, quota, expiration), écran **Transporteurs**.
- Transitaires : **AllDebrid**, **Real-Debrid**.
- Transporteur : **1fichier** (gratuit avec attente imposée = Retenu en douane, et premium).
- Portes de quai par transporteur ; vérification de disponibilité dans le bordereau
  (nom, poids, en ligne / hors ligne avant le départ).
- Tests des plugins sur des réponses HTTP enregistrées, sans dépendre des services réels en CI.

**Démo** : un lien 1fichier passe par AllDebrid, part en transit et arrive Livré ; un lien mort finit en Retours.

## 4. Collecte et déballage - 0.4

**Objectif** : l'intégration au navigateur et le traitement des fichiers reçus.

- `collecte` : serveur `:9666`, `/jdcheck.js`, `/flash/add`, `/flash/addcrypted2` ; les envois collectés
  attendent confirmation (ou partent directement selon le réglage).
- Contrôle à réception : taille, hash quand le transporteur le fournit, statut Colis endommagé.
- `postprocess` : déballage ZIP / RAR (RAR5, multi-volumes) / 7z, déclenché quand tous les volumes
  sont livrés, mots de passe (de l'envoi puis liste enregistrée), option « Jeter les cartons ».
- Interface : étapes **Déballé** et colonne correspondante, réglages de collecte et de déballage.

**Démo** : un clic sur un bouton Click'n'Load d'un site → l'envoi apparaît au quai → archives en 3 volumes
livrées puis déballées automatiquement.

## 5. Finition - 1.0

**Objectif** : une version qu'on peut proposer à d'autres.

- Écran **Réglages** complet, dont **Horaires du quai** (plages et gabarit par plage, départs De nuit).
- Interface fidèle à `docs/brand/identite.html` : étiquettes avec code-barres, tampons, états vides,
  responsive mobile, accessibilité (contraste, clavier).
- i18n FR / EN avec le lexique transposé en anglais.
- Documentation : README, installation (Docker, binaire), configuration, écrire un plugin, `openapi.yaml`.
- Projet open source : licence, CONTRIBUTING, modèles d'issues, CHANGELOG.
- Publication : releases GoReleaser (binaires Linux/macOS/Windows, amd64/arm64), image multi-arch
  `ghcr.io/laidwin/fret`.

**Démo** : quelqu'un d'autre installe Fret depuis le README seul et télécharge son premier envoi.

---

## Après la 1.0 (non planifié)

Autres transporteurs et transitaires, notifications (ntfy, webhooks), import depuis pyLoad,
multi-utilisateurs, captchas, torrent.
