ALTER TABLE core.tasks
    DROP CONSTRAINT tasks_tier_exclusive,
    DROP CONSTRAINT tasks_dan_tier_range,
    DROP CONSTRAINT tasks_kyu_tier_range,
    DROP COLUMN dan_tier,
    DROP COLUMN kyu_tier;
