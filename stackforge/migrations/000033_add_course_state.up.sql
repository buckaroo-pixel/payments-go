ALTER TABLE core.courses
    ADD COLUMN state TEXT NOT NULL DEFAULT 'live'
        CHECK (state IN ('draft', 'live', 'archived'));

ALTER TABLE core.courses ALTER COLUMN state DROP DEFAULT;
