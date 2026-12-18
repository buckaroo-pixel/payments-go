-- Задача теперь может существовать вне курса ("миссия" в общем каталоге
-- додзё вне курсов) — course_id становится
-- необязательным, а тип задачи (code_judge/ssh_sandbox), раньше бравшийся
-- из курса на лету при каждом Create/Update, теперь хранится на самой
-- задаче: для миссии без курса брать его больше неоткуда.
ALTER TABLE core.tasks ALTER COLUMN course_id DROP NOT NULL;
ALTER TABLE core.tasks ADD COLUMN type TEXT CHECK (type IN ('code_judge', 'ssh_sandbox'));
UPDATE core.tasks t SET type = c.type FROM core.courses c WHERE t.course_id = c.id;
ALTER TABLE core.tasks ALTER COLUMN type SET NOT NULL;

-- UNIQUE(course_id, slug) уже допускает несколько NULL course_id с
-- одинаковым slug (в уникальном индексе Postgres NULL не равен NULL) —
-- отдельный partial index нужен, чтобы slug'и миссий тоже были уникальны
-- между собой.
CREATE UNIQUE INDEX tasks_standalone_slug_key ON core.tasks (slug) WHERE course_id IS NULL;
