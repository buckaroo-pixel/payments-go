-- Отложенные события: у события есть назначенное время (fire_at), воркер просыпается к
-- ближайшему такому времени и публикует всё созревшее одной пачкой в outbox
-- (дальше — обычный путь: релей → RabbitMQ → подписчики). Заменяет и опрос «каждые
-- 10 минут», и журнал напоминаний: ключ dedup_key уникален, поэтому повторная
-- постановка того же события (пересохранённое расписание) ничего не дублирует, а
-- уже сработавшие записи остаются историей, чтобы событие не сработало второй раз.
CREATE TABLE core.scheduled_events (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- scope — группа событий одного владельца (например, расписание потока): при
    -- изменении владельца несработавшие события scope отменяются целиком.
    scope      TEXT NOT NULL,
    dedup_key  TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    payload    JSONB NOT NULL,
    fire_at    TIMESTAMPTZ NOT NULL,
    fired_at   TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Ближайшее и созревшее — только среди несработавших.
CREATE INDEX scheduled_events_due_idx ON core.scheduled_events (fire_at) WHERE fired_at IS NULL;
CREATE INDEX scheduled_events_scope_idx ON core.scheduled_events (scope) WHERE fired_at IS NULL;

-- Журнал напоминаний предыдущей схемы больше не нужен.
DROP TABLE core.schedule_reminders;

-- Уже заданные расписания потоков: ставим в очередь напоминания, которые ещё актуальны
-- (та же логика, что у groups.PlanReminders): «открылся» — если открытие не старше
-- суток (прошедшее срабатывает сразу), «срок скоро» — за сутки до срока (если срок уже
-- ближе суток — сразу), но не раньше открытия.
INSERT INTO core.scheduled_events (scope, dedup_key, name, payload, fire_at)
SELECT 'groups:' || s.group_id,
       'groups.reminder:' || s.group_id || ':' || s.lesson_id || ':opened:' || extract(epoch FROM s.opens_at)::bigint,
       'groups.ReminderDue',
       jsonb_build_object('group_id', s.group_id, 'lesson_id', s.lesson_id, 'kind', 'opened', 'at', s.opens_at),
       GREATEST(s.opens_at, now())
FROM core.group_lesson_schedule s
WHERE s.opens_at IS NOT NULL AND s.opens_at > now() - interval '24 hours'
ON CONFLICT DO NOTHING;

INSERT INTO core.scheduled_events (scope, dedup_key, name, payload, fire_at)
SELECT 'groups:' || s.group_id,
       'groups.reminder:' || s.group_id || ':' || s.lesson_id || ':soon:' || extract(epoch FROM s.due_at)::bigint,
       'groups.ReminderDue',
       jsonb_build_object('group_id', s.group_id, 'lesson_id', s.lesson_id, 'kind', 'soon', 'at', s.due_at),
       GREATEST(s.due_at - interval '24 hours', COALESCE(s.opens_at, '-infinity'), now())
FROM core.group_lesson_schedule s
WHERE s.due_at IS NOT NULL AND s.due_at > now()
ON CONFLICT DO NOTHING;
