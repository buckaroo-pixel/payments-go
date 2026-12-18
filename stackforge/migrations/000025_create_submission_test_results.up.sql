-- Результат по конкретному тесту/проверке чекера внутри сабмита. output
-- сабмита остаётся сырым логом как был — это не замена, а детализация:
-- список того, что именно прошло/не прошло, с именем и временем.
--
-- test_case_id — только у code_judge (стабильный якорь для "тот же тест
-- N раз подряд"); у ssh_sandbox NULL, там нет строки test_case вообще —
-- якорь для повтора там name (чекер обязан называть свои проверки, см.
-- submissions.TriggerCheck).
CREATE TABLE core.submission_test_results (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    submission_id  BIGINT NOT NULL REFERENCES core.submissions(id) ON DELETE CASCADE,
    test_case_id   BIGINT REFERENCES core.test_cases(id) ON DELETE SET NULL,
    name           TEXT NOT NULL,
    passed         BOOLEAN NOT NULL,
    duration_ms    INTEGER,
    output         TEXT,
    position       SMALLINT NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX submission_test_results_submission_id_idx ON core.submission_test_results (submission_id, position);
