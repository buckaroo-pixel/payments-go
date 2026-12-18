-- Сезон — календарный месяц (UTC). Закрывается лениво на первом чтении
-- после границы месяца (см. seasons, command.Sync): CAS по closed_at IS NULL
-- делает закрытие идемпотентным.
CREATE TABLE core.seasons (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    period DATE NOT NULL UNIQUE CHECK (period = date_trunc('month', period)::date),
    closed_at TIMESTAMPTZ,
    winner_id BIGINT REFERENCES core.users(id) ON DELETE SET NULL
);

-- Итоговая таблица закрытого сезона — замороженная копия лестницы очков.
CREATE TABLE core.season_standings (
    season_id BIGINT NOT NULL REFERENCES core.seasons(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    place INT NOT NULL,
    points INT NOT NULL,
    solved INT NOT NULL,
    PRIMARY KEY (season_id, user_id)
);
CREATE INDEX season_standings_place_idx ON core.season_standings (season_id, place);

-- Недельный снимок мест лестницы на понедельник 00:00 UTC — опорная точка
-- колонки "движение за неделю".
CREATE TABLE core.ladder_snapshots (
    week_start DATE NOT NULL,
    user_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    place INT NOT NULL,
    points INT NOT NULL,
    PRIMARY KEY (week_start, user_id)
);
