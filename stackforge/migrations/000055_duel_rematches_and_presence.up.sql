ALTER TABLE core.duels
    ADD COLUMN rematch_of_id BIGINT REFERENCES core.duels(id) ON DELETE SET NULL,
    ADD COLUMN finish_reason TEXT CHECK (finish_reason IS NULL OR finish_reason IN ('solved', 'conceded', 'timeout'));

-- У одной сыгранной дуэли может быть только одно продолжение. Если оба
-- участника предложат реванш одновременно, уникальный индекс оставит один
-- общий вызов, а оба запроса получат его из FindRematchBySource.
CREATE UNIQUE INDEX duels_one_rematch_idx
    ON core.duels (rematch_of_id)
    WHERE rematch_of_id IS NOT NULL;

-- Присутствие эфемерно по смыслу, но хранится в Postgres, чтобы статус не
-- зависел от конкретного экземпляра core-api. Записи удаляются вместе с
-- дуэлью; актуальность определяется heartbeat на чтении.
CREATE TABLE core.duel_presence (
    duel_id      BIGINT NOT NULL REFERENCES core.duels(id) ON DELETE CASCADE,
    user_id      BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    present      BOOLEAN NOT NULL DEFAULT TRUE,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (duel_id, user_id)
);
