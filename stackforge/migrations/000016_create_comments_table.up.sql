-- Comment — комментарий к задаче. Обязательная ссылка на submission_id —
-- не отдельное поле "для галочки":
-- именно она гейтит "комментировать может только тот, кто решил" (сабмит
-- должен принадлежать автору, этой же задаче и быть в статусе passed —
-- проверяется в comments.Service.Create, а не в схеме) и даёт материал
-- "как человек решил", отображаемый вместе с комментарием.
CREATE TABLE core.comments (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id       BIGINT NOT NULL REFERENCES core.tasks(id) ON DELETE CASCADE,
    user_id       BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    submission_id BIGINT NOT NULL REFERENCES core.submissions(id) ON DELETE CASCADE,
    text          TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX comments_task_id_idx ON core.comments (task_id, created_at);
