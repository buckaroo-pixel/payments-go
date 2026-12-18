CREATE TABLE core.sandbox_sessions (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES core.tasks(id) ON DELETE CASCADE,
    user_id     BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    sandbox_id  TEXT NOT NULL,
    -- ip:port песочницы во внутренней docker-сети, только для ttyd-proxy.
    address     TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, user_id)
);
