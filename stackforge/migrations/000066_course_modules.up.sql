-- Разделы (модули) курса — необязательная группировка уроков. Порядок уроков
-- по-прежнему один на курс (lessons.position); раздел — подпись на подряд
-- идущих уроках, поэтому всё, что читает уроки по порядку (оглавление,
-- «Продолжить», журнал), остаётся как есть. Курс без разделов выглядит и
-- работает как раньше. position раздела нужен только экрану автора: порядок
-- пустых разделов.
CREATE TABLE core.course_modules (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id  BIGINT NOT NULL REFERENCES core.courses(id) ON DELETE CASCADE,
    title      TEXT NOT NULL CHECK (length(btrim(title)) > 0),
    position   INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX course_modules_course_id_idx ON core.course_modules (course_id, position, id);

-- Удаление раздела не удаляет уроки: они остаются в курсе без раздела.
ALTER TABLE core.lessons ADD COLUMN module_id BIGINT REFERENCES core.course_modules(id) ON DELETE SET NULL;
CREATE INDEX lessons_module_id_idx ON core.lessons (module_id) WHERE module_id IS NOT NULL;
