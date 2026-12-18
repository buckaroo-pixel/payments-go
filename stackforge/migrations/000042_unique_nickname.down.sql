ALTER TABLE core.users ALTER COLUMN nickname SET DEFAULT '';
DROP INDEX IF EXISTS core.users_nickname_lower_key;
