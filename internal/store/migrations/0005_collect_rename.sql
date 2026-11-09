-- The collection service is named "collect" in code and data: rename the values saved by earlier builds.
UPDATE settings SET key = 'collect.settings'
WHERE key = 'collecte.settings'
  AND NOT EXISTS (SELECT 1 FROM settings WHERE key = 'collect.settings');
DELETE FROM settings WHERE key = 'collecte.settings';
UPDATE packages SET source = 'collect' WHERE source = 'collecte';
