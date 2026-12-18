CREATE TABLE core.test_cases (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id         BIGINT NOT NULL REFERENCES core.tasks(id) ON DELETE CASCADE,
    input           TEXT NOT NULL DEFAULT '',
    expected_output TEXT NOT NULL,
    -- hidden-кейсы студенту не показываем вообще (ни вход, ни ожидаемый выход).
    hidden          BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
