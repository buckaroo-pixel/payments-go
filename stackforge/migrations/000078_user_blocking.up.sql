-- Блокировка аккаунта администратором: заблокированный не входит и не
-- обновляет сессию (refresh отзывается при блокировке). Причина видна
-- только админу и самому пользователю при попытке входа.
ALTER TABLE core.users
    ADD COLUMN blocked_at TIMESTAMPTZ,
    ADD COLUMN blocked_reason VARCHAR(200) NOT NULL DEFAULT '';
CREATE INDEX users_blocked_idx ON core.users (blocked_at) WHERE blocked_at IS NOT NULL;
