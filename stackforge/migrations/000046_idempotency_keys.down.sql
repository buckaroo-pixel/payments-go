DROP INDEX IF EXISTS core.duels_one_pending_idx;
DROP INDEX IF EXISTS core.demo_requests_dedup_idx;
ALTER TABLE core.demo_requests DROP COLUMN crm_sending_at;
DROP INDEX IF EXISTS core.notifications_user_dedup_key_idx;
ALTER TABLE core.notifications DROP COLUMN dedup_key;
DROP INDEX IF EXISTS core.activity_user_dedup_key_idx;
ALTER TABLE core.activity DROP COLUMN dedup_key;
