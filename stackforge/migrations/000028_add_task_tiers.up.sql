ALTER TABLE core.tasks
    ADD COLUMN kyu_tier SMALLINT,
    ADD COLUMN dan_tier SMALLINT,
    ADD CONSTRAINT tasks_kyu_tier_range CHECK (kyu_tier IS NULL OR kyu_tier BETWEEN 1 AND 10),
    ADD CONSTRAINT tasks_dan_tier_range CHECK (dan_tier IS NULL OR dan_tier BETWEEN 1 AND 7),
    ADD CONSTRAINT tasks_tier_exclusive CHECK (NOT (kyu_tier IS NOT NULL AND dan_tier IS NOT NULL));
