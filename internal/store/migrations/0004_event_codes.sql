-- Translatable tracking history: stable code and parameters (JSON); the plain message stays as fallback.
ALTER TABLE file_events ADD COLUMN code TEXT NOT NULL DEFAULT '';
ALTER TABLE file_events ADD COLUMN args TEXT NOT NULL DEFAULT '';
