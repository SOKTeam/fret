-- Etat detaille des comptes, rempli a chaque verification aupres du service.
ALTER TABLE accounts ADD COLUMN premium  INTEGER NOT NULL DEFAULT 0;
ALTER TABLE accounts ADD COLUMN username TEXT    NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN detail   TEXT    NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN error    TEXT    NOT NULL DEFAULT '';
