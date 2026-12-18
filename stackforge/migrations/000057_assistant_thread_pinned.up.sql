-- Закреплённые чаты Stacky: показываются в начале списка. Закрепление не
-- двигает updated_at (это не активность в чате), поэтому отдельный флаг.
ALTER TABLE core.assistant_threads ADD COLUMN pinned BOOLEAN NOT NULL DEFAULT false;

DROP INDEX core.assistant_threads_user_updated_idx;
CREATE INDEX assistant_threads_user_updated_idx
    ON core.assistant_threads (user_id, pinned DESC, updated_at DESC, id DESC);
