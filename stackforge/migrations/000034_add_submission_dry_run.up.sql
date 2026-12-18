ALTER TABLE core.submissions ADD COLUMN dry_run BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE core.submissions ALTER COLUMN dry_run DROP DEFAULT;
