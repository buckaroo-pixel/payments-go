CREATE TABLE core.submissions (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id     BIGINT NOT NULL REFERENCES core.tasks(id) ON DELETE CASCADE,
    user_id     BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    status      TEXT NOT NULL CHECK (status IN ('pending', 'passed', 'failed', 'manual_review')),
    code        TEXT,
    output      TEXT,
    graded_by   BIGINT REFERENCES core.users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
