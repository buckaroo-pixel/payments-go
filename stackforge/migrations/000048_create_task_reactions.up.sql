-- Оценка задачи пользователем: «нравится»/«не нравится», одна на пару
-- (пользователь, задача). Наружу уходит только число «нравится» и своя
-- оценка — число «не нравится» не показывается нигде.
CREATE TABLE core.task_reactions (
    user_id    BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    task_id    BIGINT NOT NULL REFERENCES core.tasks(id) ON DELETE CASCADE,
    value      TEXT NOT NULL CHECK (value IN ('like', 'dislike')),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, task_id)
);

CREATE INDEX task_reactions_task_id_idx ON core.task_reactions (task_id, value);
