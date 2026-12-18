-- Ответы на комментарии и мягкое удаление (страница задачи, «Дискуссия»).
--
-- parent_id — корневой комментарий ветки: вложенность ровно в один уровень,
-- ответ на ответ крепится к тому же корню (это правило держит
-- comments.Service.Create, а не схема). reply_to_user_id — кому отвечали
-- («ответ @ник»), NULL у корня.
--
-- deleted_at — удалённый корень с живыми ответами остаётся в выдаче
-- заглушкой «комментарий удалён», чтобы ответы не повисли без контекста;
-- текст при удалении стирается. Удалённый ответ и удалённый корень без
-- ответов в выдачу не попадают.
ALTER TABLE core.comments
    ADD COLUMN parent_id BIGINT REFERENCES core.comments(id) ON DELETE CASCADE,
    ADD COLUMN reply_to_user_id BIGINT REFERENCES core.users(id) ON DELETE SET NULL,
    ADD COLUMN deleted_at TIMESTAMPTZ;

CREATE INDEX comments_parent_id_idx ON core.comments (parent_id) WHERE parent_id IS NOT NULL;
