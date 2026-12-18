-- Расписание потока вуза: когда по плану открывается урок и до какого срока его
-- надо пройти. Это подсказки, а не замки: урок доступен всегда (блокировать его —
-- не будем, см. CLAUDE.md), расписание лишь говорит студенту «открывается с…» и
-- «срок до…», а преподавателю — кто просрочил. Строки нет — у урока нет ни
-- даты открытия, ни срока. Расписание есть только у потока, то есть у курса
-- вуза: самостоятельные платформенные курсы идут в своём темпе.
CREATE TABLE core.group_lesson_schedule (
    group_id  BIGINT NOT NULL REFERENCES core.groups(id) ON DELETE CASCADE,
    lesson_id BIGINT NOT NULL REFERENCES core.lessons(id) ON DELETE CASCADE,
    opens_at  TIMESTAMPTZ,
    due_at    TIMESTAMPTZ,
    PRIMARY KEY (group_id, lesson_id),
    CHECK (opens_at IS NOT NULL OR due_at IS NOT NULL),
    CHECK (opens_at IS NULL OR due_at IS NULL OR opens_at <= due_at)
);
