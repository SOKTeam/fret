-- Files of a folder link (consignment) keep their place in the folder tree: subfolder relative to
-- the shipment's warehouse folder, "" for its root.
ALTER TABLE files ADD COLUMN subdir TEXT NOT NULL DEFAULT '';
