-- note_date — обычная колонка, не created_at::date в индексе: приведение
-- timestamptz к date зависит от TimeZone сессии, Postgres не даёт строить
-- индекс на таком выражении (требует IMMUTABLE). Проставляется на инсерте
-- тем же значением даты, что application-слой использует для проверки
-- лимита (см. groups, Repository.SaveTeacherNote/HasNoteToday) — не
-- вычисляется в БД по умолчанию, чтобы обе стороны не могли разойтись из-за
-- разных часовых поясов сессии.
CREATE TABLE core.teacher_notes (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    teacher_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    student_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    body VARCHAR(200) NOT NULL,
    note_date DATE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Не больше одной заметки в день на пару (преподаватель, студент) — см.
-- CLAUDE.md, Волна 2, Блок 7. Уникальный индекс — подстраховка поверх
-- проверки в application-слое, не единственный механизм (гонка двух
-- одновременных запросов всё равно должна быть невозможна, а не просто
-- редка).
CREATE UNIQUE INDEX teacher_notes_one_per_day_idx ON core.teacher_notes (teacher_id, student_id, note_date);

CREATE INDEX teacher_notes_student_id_idx ON core.teacher_notes (student_id, created_at DESC);
