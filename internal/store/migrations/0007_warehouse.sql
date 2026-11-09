-- Warehouse: a fully delivered shipment leaves the dock and is stored (stored_at, unix time; 0 = on
-- the dock). unpacked_items records what each unpacking placed in the warehouse (paths relative to
-- the warehouse root, top-level items only), so that deleting a shipment's files can remove them.
ALTER TABLE packages ADD COLUMN stored_at INTEGER NOT NULL DEFAULT 0;
CREATE INDEX packages_stored ON packages (stored_at);

CREATE TABLE unpacked_items (
    package_id INTEGER NOT NULL REFERENCES packages (id) ON DELETE CASCADE,
    path       TEXT    NOT NULL
);
CREATE INDEX unpacked_items_package ON unpacked_items (package_id);
