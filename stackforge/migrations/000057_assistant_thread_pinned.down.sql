DROP INDEX core.assistant_threads_user_updated_idx;
CREATE INDEX assistant_threads_user_updated_idx
    ON core.assistant_threads (user_id, updated_at DESC, id DESC);

ALTER TABLE core.assistant_threads DROP COLUMN pinned;
