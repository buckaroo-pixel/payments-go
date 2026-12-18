DROP INDEX core.users_blocked_idx; ALTER TABLE core.users DROP COLUMN blocked_reason, DROP COLUMN blocked_at;
