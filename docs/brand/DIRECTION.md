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

## Identité (provisoire, à affiner)

- **Logo** : carré jaune signalisation, F au pochoir, code-barres d'étiquette.
- **Couleurs** : asphalte `#111213`, jaune signalisation `#FFC400`, papier d'étiquette `#F4F3EC`,
  rouge retour `#E2412B`, vert livré `#2F9E5C`.
- **Typographies** : Big Shoulders Stencil Display (titres pochoir), IBM Plex Sans Condensed (texte),
  IBM Plex Mono (numéros, débits), Libre Barcode 128 (codes-barres).
- **Motifs** : étiquettes d'expédition, tampons inclinés, bandes de signalisation hachurées,
  rideaux des portes de quai.

## Écrans de référence

- **Le quai** : 4 portes de quai (slots) + colonnes À quai / En transit / Livré / Déballé / Retours.

## Nom

`fret` - CLI `fret add <url>`, image `ghcr.io/laidwin/fret`. Compte GitHub `fret` libre ;
homonyme notable : NASA FRET (outil d'exigences, domaine différent).
