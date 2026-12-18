-- Идемпотентность побочных эффектов (см. CLAUDE.md, «Идемпотентность»).
--
-- 1. Лента активности и колокольчик: ключ дедупликации на строку. Отметка
--    core.event_processed ставится ПОСЛЕ обработчика, поэтому падение между
--    ними (или ретрай частично отработавшего обработчика) повторяет его —
--    повтор обязан упереться в уникальный ключ, а не дописать вторую строку.
--    Старые строки остаются без ключа (NULL под индекс не попадает).
ALTER TABLE core.activity ADD COLUMN dedup_key TEXT;
CREATE UNIQUE INDEX activity_user_dedup_key_idx ON core.activity (user_id, dedup_key) WHERE dedup_key IS NOT NULL;

-- Уже накопленные дубли проекции — повторные «закрыт урок», «сдана задача»
-- (повторное решение и пробные запуски) и «ранг вырос» с тем же текстом у
-- того же пользователя: оставляем самую раннюю строку.
DELETE FROM core.activity a
USING core.activity b
WHERE a.user_id = b.user_id
  AND a.kind = b.kind
  AND a.title = b.title
  AND a.kind IN ('lesson_closed', 'submission_passed', 'rank_increased')
  AND a.id > b.id;

ALTER TABLE core.notifications ADD COLUMN dedup_key TEXT;
CREATE UNIQUE INDEX notifications_user_dedup_key_idx ON core.notifications (user_id, dedup_key) WHERE dedup_key IS NOT NULL;

-- 2. Заявка на демо: аренда отправки в CRM. CRM на каждый вызов заводит
--    новую сделку, поэтому отправку одной заявки одновременно из консьюмера
--    и по кнопке админа (или двойным кликом) пропускает только тот, кто
--    первым взял аренду; зависшая аренда истекает сама.
ALTER TABLE core.demo_requests ADD COLUMN crm_sending_at TIMESTAMPTZ;
CREATE INDEX demo_requests_dedup_idx ON core.demo_requests (lower(email), created_at DESC);

-- 3. Дуэль: один ожидающий вызов на тройку (кто, кого, задача). Двойной
--    клик «Вызвать» больше не плодит два вызова и два уведомления. Старые
--    дубли (кроме самого свежего) — отменены вызвавшим.
UPDATE core.duels d
SET status = 'cancelled'
WHERE d.status = 'pending'
  AND EXISTS (
      SELECT 1 FROM core.duels o
      WHERE o.status = 'pending'
        AND o.challenger_id = d.challenger_id
        AND o.opponent_id = d.opponent_id
        AND o.task_id = d.task_id
        AND o.id > d.id
  );
CREATE UNIQUE INDEX duels_one_pending_idx ON core.duels (challenger_id, opponent_id, task_id) WHERE status = 'pending';
