-- Лента активности (Волна 2, Блок 5) — настоящая проекция, наполняется
-- только консьюмером доменных событий (submissions.Graded, duels.Finished),
-- никогда не пересобирается на лету из сабмитов/дуэлей при чтении (см.
-- CLAUDE.md).
CREATE TABLE core.activity (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('submission_passed', 'duel_played', 'lesson_closed', 'rank_increased')),
    -- title/gain — готовый человекочитаемый текст, посчитанный один раз
    -- консьюмером при записи (см. CLAUDE.md, "производные данные считаются
    -- на сервере") — не пересобирается из связанных таблиц на каждое чтение.
    title TEXT NOT NULL,
    gain TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX activity_user_id_occurred_at_idx ON core.activity (user_id, occurred_at DESC);

-- Снимок очков додзё/кю/дана на момент последней записи в ленту — чтобы
-- отличить "ранг вырос" от простого начисления очков без смены ступени, и
-- чтобы посчитать "+N" в сдаче как разницу с прошлым разом (см. Волна 2,
-- Блок 5): ничего из этого больше нигде не хранится (rank и DojoPoints —
-- чистое чтение, пересчитываются каждый раз с нуля), поэтому "было/стало"
-- держит только потребитель этой ленты.
CREATE TABLE core.activity_rank_snapshot (
    user_id BIGINT PRIMARY KEY REFERENCES core.users(id) ON DELETE CASCADE,
    dojo_points INT NOT NULL DEFAULT 0,
    kyu INT,
    dan INT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
