DROP INDEX IF EXISTS core.tasks_standalone_slug_key;
ALTER TABLE core.tasks DROP COLUMN type;
ALTER TABLE core.tasks ALTER COLUMN course_id SET NOT NULL;
