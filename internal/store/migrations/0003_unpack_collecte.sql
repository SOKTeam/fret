-- Deballage : archive deballee, ou motif d'echec (mot de passe, volume manquant...).
ALTER TABLE files ADD COLUMN unpacked     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN unpack_error TEXT    NOT NULL DEFAULT '';

-- Collecte : envoi recu par Click'n'Load, en attente de confirmation avant depart.
ALTER TABLE packages ADD COLUMN held   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN source TEXT    NOT NULL DEFAULT '';
