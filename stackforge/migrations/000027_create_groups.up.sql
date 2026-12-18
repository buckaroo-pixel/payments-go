-- Поток/группа — часть договора с вузом: конкретная когорта студентов на
-- конкретном курсе, за которой закреплён один преподаватель (owner_id).
-- Заводит только admin платформы (у вуза своей админки нет), состав правит
-- владелец или admin. Один преподаватель на поток сейчас — если понадобится
-- несколько, добавится join-таблица group_teachers, owner_id не ломается.
CREATE TABLE core.groups (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         TEXT NOT NULL,
    institution  TEXT NOT NULL,
    term         TEXT NOT NULL,
    course_id    BIGINT NOT NULL REFERENCES core.courses(id) ON DELETE CASCADE,
    owner_id     BIGINT NOT NULL REFERENCES core.users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX groups_owner_id_idx ON core.groups (owner_id);
CREATE INDEX groups_course_id_idx ON core.groups (course_id);

CREATE TABLE core.group_members (
    group_id  BIGINT NOT NULL REFERENCES core.groups(id) ON DELETE CASCADE,
    user_id   BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    added_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_members_user_id_idx ON core.group_members (user_id);
