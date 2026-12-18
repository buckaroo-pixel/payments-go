-- Режим почты уведомлений: «сразу» (instant) — каждое уведомление отдельным письмом,
-- «раз в день» (daily) — накопленное собирается в одно письмо утром. Часовой пояс нужен,
-- чтобы «утро» было утром у человека. Строки нет — действует режим «сразу».
CREATE TABLE core.notification_settings (
    user_id    BIGINT PRIMARY KEY REFERENCES core.users(id) ON DELETE CASCADE,
    email_mode TEXT NOT NULL DEFAULT 'instant' CHECK (email_mode IN ('instant', 'daily')),
    timezone   TEXT NOT NULL DEFAULT 'Europe/Moscow'
);

-- Очередь дайджеста: уведомления, которые ждут утреннего письма. Уникальность
-- (пользователь, ключ) — повторная доставка события второй раз пункт не добавит.
-- Статус: pending — ждёт письма, sent — ушло, skipped — не отправлено (SMTP не настроен,
-- почта не подтверждена); пропущенное задним числом не отправляется.
CREATE TABLE core.email_digest_items (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    dedup_key  TEXT NOT NULL,
    kind       TEXT NOT NULL,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL,
    link       TEXT,
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'skipped')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, dedup_key)
);
CREATE INDEX email_digest_items_pending_idx ON core.email_digest_items (user_id, id) WHERE status = 'pending';
