-- duel_id — привязка сдачи к дуэли, проставляется сервером на создании
-- сабмита (см. submissions.Service, ActiveDuelFinder), не клиентом.
-- SET NULL, не CASCADE — потеря привязки к дуэли не должна стирать уже
-- накопленный сабмит, тот же приём, что и tasks.lesson_id (см. миграцию
-- 000015). Индекс — под "последняя/лучшая сдача участника в этой дуэли"
-- (Волна 2, Блок 1: полоса прогресса соперника).
ALTER TABLE core.submissions ADD COLUMN duel_id BIGINT REFERENCES core.duels(id) ON DELETE SET NULL;
CREATE INDEX submissions_duel_id_user_id_idx ON core.submissions (duel_id, user_id, id DESC);
