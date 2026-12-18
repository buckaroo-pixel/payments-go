-- Журнал отправленных напоминаний по расписанию потока: одна запись на (поток,
-- урок, вид, момент из расписания). Тикер воркера видит урок в окне напоминания
-- много раз подряд (каждые 10 минут в течение суток) — запись в этом журнале в
-- той же транзакции, что и публикация события, даёт ровно одно событие на
-- напоминание. Перенос срока меняет момент и даёт новую запись, то есть новое
-- напоминание.
CREATE TABLE core.schedule_reminders (
    group_id   BIGINT NOT NULL REFERENCES core.groups(id) ON DELETE CASCADE,
    lesson_id  BIGINT NOT NULL REFERENCES core.lessons(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('opened', 'soon')),
    at         TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, lesson_id, kind, at)
);
