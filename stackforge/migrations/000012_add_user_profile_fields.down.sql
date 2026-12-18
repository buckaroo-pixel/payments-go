ALTER TABLE core.users DROP COLUMN email_verified;
ALTER TABLE core.users DROP CONSTRAINT users_email_key;
ALTER TABLE core.users DROP COLUMN last_name;
ALTER TABLE core.users DROP COLUMN first_name;
ALTER TABLE core.users RENAME COLUMN nickname TO display_name;
