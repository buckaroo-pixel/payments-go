-- Duel — вызов на дуэль между двумя пользователями на конкретной задаче:
-- кто первым получит passed-сабмит по этой задаче после начала дуэли — тот
-- победил. Гонка отслеживается подпиской duels.Service на существующее
-- событие submissions.Graded, без изменений в самом домене submissions
-- (см. internal/duels/service.go).
CREATE TABLE core.duels (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id       BIGINT NOT NULL REFERENCES core.tasks(id) ON DELETE CASCADE,
    challenger_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    opponent_id   BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    mode          TEXT NOT NULL CHECK (mode IN ('friendly', 'ranked')),
    status        TEXT NOT NULL CHECK (status IN ('pending', 'active', 'finished', 'declined', 'cancelled', 'expired')),
    winner_id     BIGINT REFERENCES core.users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at    TIMESTAMPTZ,
    finished_at   TIMESTAMPTZ,
    CHECK (challenger_id <> opponent_id)
);

-- "Мои дуэли" (приглашения+активные+история) и поиск активной дуэли по
-- участнику+задаче на каждый Graded — оба должны бить в индекс, не в скан.
CREATE INDEX duels_participant_idx ON core.duels (challenger_id, status);
CREATE INDEX duels_opponent_idx ON core.duels (opponent_id, status);
CREATE INDEX duels_active_task_idx ON core.duels (task_id, status) WHERE status = 'active';

-- Дан/Эло — отдельный трек поверх кю-лестницы (см. rank/rank.go), меняется
-- только рейтинговыми дуэлями. Собственная таблица, а не колонка в
-- core.users — доменом владеет duels, users про неё ничего не знает.
CREATE TABLE core.duel_ratings (
    user_id    BIGINT PRIMARY KEY REFERENCES core.users(id) ON DELETE CASCADE,
    rating     INT NOT NULL DEFAULT 1000,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
