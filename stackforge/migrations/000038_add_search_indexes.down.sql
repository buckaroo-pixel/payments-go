DROP INDEX IF EXISTS core.tasks_description_trgm_idx;
DROP INDEX IF EXISTS core.tasks_title_trgm_idx;
DROP INDEX IF EXISTS core.courses_description_trgm_idx;
DROP INDEX IF EXISTS core.courses_title_trgm_idx;
-- Расширение pg_trgm не удаляем: им могут пользоваться и другие индексы.
