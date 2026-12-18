DELETE FROM core.comments WHERE parent_id IS NOT NULL OR deleted_at IS NOT NULL;
DROP INDEX IF EXISTS core.comments_parent_id_idx;
ALTER TABLE core.comments
    DROP COLUMN deleted_at,
    DROP COLUMN reply_to_user_id,
    DROP COLUMN parent_id;
