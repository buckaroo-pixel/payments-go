TRUNCATE TABLE core.users CASCADE;

ALTER TABLE core.users DROP COLUMN role;
ALTER TABLE core.users DROP COLUMN password_hash;
ALTER TABLE core.users ADD COLUMN keycloak_sub UUID NOT NULL UNIQUE;
