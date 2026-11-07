# Direction de marque - Fret

> Choisie le 2026-11-07 parmi cinq univers (Fret, Pli, Terminus, Brigade, Downlink, Paddock).
> Explorations conservées dans `explorations/`.

## Principe

Comme Fanzine avec son kiosque, **la métaphore est le vocabulaire de l'appli** : du nom aux libellés,
tout parle logistique. Chaque fichier voyage en colis, et l'on suit l'envoi jusqu'au déballage.

## Lexique

| pyLoad / technique | Fret |
|---|---|
| Fichier | Colis n° FR-0042 |
| Paquet | Envoi |
| Hébergeur (1fichier…) | Transporteur |
| Debrid (AllDebrid, Real-Debrid…) | Transitaire |
| File d'attente | Le quai |
| Slot simultané | Porte de quai |
| Limite de débit | Gabarit |
| Click'n'Load | Collecte |
| Extraction | Déballage |
| Vérification d'intégrité | Contrôle à réception |
| Lien mort | Retour expéditeur |
| Ajouter des liens | Nouvel envoi |
| Dossier de destination | Entrepôt |

Étapes de suivi d'un colis : **Pris en charge → En transit → Livré → Déballé** (+ **Retours**).

## Identité (v1, validée le 2026-11-07)

Référence visuelle complète : [`identite.html`](identite.html) (logo, couleurs, typo, statuts, composants, 5 écrans).

### Logo - `logo/`

| Fichier | Usage |
|---|---|
| `fret-icon.svg` | Icône de référence (plaque jaune, F pochoir, code-barres) |
| `fret-icon-inverse.svg` | Sur fond jaune |
| `fret-icon-mono.svg` | Impression, monochrome |
| `fret-favicon.svg` | 16 px, version simplifiée |
| `fret-logotype.svg` | Icône + « FRET » (Big Shoulders Stencil 900) |

Construction : grille 64, rayon 6, ponts de pochoir de 3, code-barres de 7 barres aligné sur le pied de la hampe.

### Couleurs - `tokens.css`

- **Quai de nuit** (défaut) : asphalte `#111213`, bitume `#18191B`, craie `#EFEEE8`, béton `#A3A199`.
- **Quai de jour** : dalle `#EBEBE6`, carton blanc `#FFFFFF`, asphalte `#111213`, béton `#55544F`, ocre `#8A6A00` (texte accent).
- **Signalisation** `#FFC400` : actions uniquement, toujours en fond avec texte asphalte.
- **Étiquette** `#F4F3EC` : tout colis s'affiche sur papier d'étiquette.
- **Tampons** : livré vert, retour rouge, douane/transitaire bleu, avis de passage orange.

### Typographie

Big Shoulders Stencil Display (titres, tampons, capitales) · IBM Plex Sans Condensed (interface) ·
IBM Plex Mono (numéros, débits, heures, chemins) · Libre Barcode 128 (étiquettes, généré depuis le n° de colis).

## Statuts (référence pour les libellés du code)

| État moteur | Dans Fret | Tampon | Couleur |
|---|---|---|---|
| `queued` | À quai | À QUAI | béton |
| `resolving` | Chez le transitaire | TRANSITAIRE | bleu |
| `waiting` | Retenu en douane | EN DOUANE · 45 S | bleu |
| `downloading` | En transit | EN TRANSIT | jaune |
| `retrying` | Avis de passage | AVIS DE PASSAGE | orange |
| `paused` | Bloqué au quai | BLOQUÉ | béton |
| `verifying` | Contrôle à réception | CONTRÔLE | jaune |
| `extracting` | Déballage | DÉBALLAGE | jaune |
| `finished` | Livré · déballé | LIVRÉ | vert |
| `offline` | Retour expéditeur | RETOUR EXPÉDITEUR | rouge |
| `corrupted` | Colis endommagé | ENDOMMAGÉ | rouge |
| `duplicate` | Déjà en entrepôt | DÉJÀ REÇU | béton |

Autres termes : **Agréé** (transitaire valide), **Fermé** (transporteur hors service), **Quai vide** (état vide),
**Horaires du quai** (planning de débit), **Jeter les cartons** (supprimer les archives après déballage),
priorités **Standard / Express / De nuit**.

## Écrans de référence

- **Le quai** : portes de quai (slots) + colonnes À quai / En transit / Livré / Déballé / Retours.
- **Nouvel envoi** : bordereau (liens collés → colis détectés, transporteur, poids, disponibilité), options d'expédition, aperçu de l'étiquette.
- **Détail du colis** : étiquette, segments, historique de suivi horodaté.
- **Transporteurs** : transitaires (debrid) puis transporteurs (hébergeurs) avec tampon d'état.
- **Réglages** : gabarit, portes de quai, horaires du quai, entrepôt & collecte.

## Nom

`fret` - CLI `fret add <url>`, image `ghcr.io/laidwin/fret`. Compte GitHub `fret` libre ;
homonyme notable : NASA FRET (outil d'exigences, domaine différent).
