CREATE TABLE core.schedule_reminders (
    group_id   BIGINT NOT NULL REFERENCES core.groups(id) ON DELETE CASCADE,
    lesson_id  BIGINT NOT NULL REFERENCES core.lessons(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('opened', 'soon')),
    at         TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, lesson_id, kind, at)
);
DROP TABLE core.scheduled_events;
