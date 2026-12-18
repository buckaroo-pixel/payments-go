-- Приглашения на курс (энролл теперь закрыт для самозаписи, попасть на
-- курс можно только по приглашению):
-- ручное — конкретному email, либо ссылка — общая, без привязки к email,
-- claim'ится тем, кто первым перейдёт по ссылке. Токен — отдельная колонка
-- (не id), чтобы ссылку нельзя было подобрать перебором id.
CREATE TABLE core.course_invites (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id   BIGINT NOT NULL REFERENCES core.courses(id) ON DELETE CASCADE,
    invited_by  BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    email       TEXT,
    token       UUID NOT NULL DEFAULT gen_random_uuid() UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    redeemed_at TIMESTAMPTZ,
    redeemed_by BIGINT REFERENCES core.users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX course_invites_course_id_idx ON core.course_invites (course_id);

-- Автопогашение приглашений email-адресу при регистрации (см.
-- invites.Service.RedeemPendingForEmail) бьёт именно в этот индекс —
-- частичный, только по неистраченным и ещё не погашенным приглашениям.
CREATE INDEX course_invites_pending_email_idx ON core.course_invites (lower(email))
    WHERE email IS NOT NULL AND redeemed_at IS NULL;
