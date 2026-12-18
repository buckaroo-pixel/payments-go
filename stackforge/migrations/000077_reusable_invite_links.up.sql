-- Многоразовая ссылка-приглашение на курс: по ней записываются многие, а не
-- первый перешедший. Срок (expires_at) уже есть; лимит записей необязателен.
-- Погашение такой ссылки не ставит redeemed_at — «погашает» её истечение,
-- исчерпание лимита или отзыв. Кто и когда записался — core.course_invite_uses
-- (повторный переход того же человека — не вторая запись).
ALTER TABLE core.course_invites
    ADD COLUMN multi_use BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN max_uses INT CHECK (max_uses IS NULL OR max_uses > 0),
    ADD COLUMN uses_count INT NOT NULL DEFAULT 0,
    ADD CONSTRAINT course_invites_multi_use_is_link CHECK (NOT multi_use OR email IS NULL);

CREATE TABLE core.course_invite_uses (
    invite_id BIGINT NOT NULL REFERENCES core.course_invites (id) ON DELETE CASCADE,
    user_id   BIGINT NOT NULL REFERENCES core.users (id) ON DELETE CASCADE,
    used_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (invite_id, user_id)
);
