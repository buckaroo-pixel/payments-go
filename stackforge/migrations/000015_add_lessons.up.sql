-- Lesson — теория курса, подкреплённая практикой. Живёт только внутри курса:
-- урок без курса лишён смысла (нечего
-- проходить по порядку) — в отличие от задачи, у которой course_id уже
-- необязателен (см. 000014_make_tasks_course_optional).
CREATE TABLE core.lessons (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id  BIGINT NOT NULL REFERENCES core.courses(id) ON DELETE CASCADE,
    slug       TEXT NOT NULL,
    title      TEXT NOT NULL,
    theory     TEXT NOT NULL DEFAULT '',
    position   INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (course_id, slug)
);

-- Задача может быть практикой конкретного урока — необязательно: старые и
-- вне-курсовые задачи (миссии) lesson_id не имеют. ON DELETE SET NULL, а не
-- CASCADE — удаление урока не должно тихо стирать уже накопленные сабмиты
-- по его практике, только отвязать задачу от урока.
ALTER TABLE core.tasks ADD COLUMN lesson_id BIGINT REFERENCES core.lessons(id) ON DELETE SET NULL;
