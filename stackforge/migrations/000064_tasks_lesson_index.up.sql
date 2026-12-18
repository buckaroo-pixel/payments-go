-- Индекс по tasks.lesson_id: по нему идут практика урока (ListTasksByLesson)
-- и каскад ON DELETE SET NULL при удалении урока — без индекса оба места
-- сканируют всю таблицу задач. Частичный: у миссий вне курса урока нет.
CREATE INDEX tasks_lesson_id_idx ON core.tasks (lesson_id) WHERE lesson_id IS NOT NULL;
