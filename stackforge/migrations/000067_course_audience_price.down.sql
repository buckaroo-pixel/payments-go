ALTER TABLE core.courses
    DROP CONSTRAINT courses_price_only_platform,
    DROP COLUMN price_rub,
    DROP COLUMN audience;
