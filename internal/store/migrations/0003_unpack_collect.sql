-- Unpacking: archive unpacked, or reason of failure (password, missing volume...).
ALTER TABLE files ADD COLUMN unpacked     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE files ADD COLUMN unpack_error TEXT    NOT NULL DEFAULT '';

-- Collection: package received through Click'n'Load, awaiting confirmation before departure.
ALTER TABLE packages ADD COLUMN held   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE packages ADD COLUMN source TEXT    NOT NULL DEFAULT '';
