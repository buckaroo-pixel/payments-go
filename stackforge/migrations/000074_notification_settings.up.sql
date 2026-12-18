-- Настройки уведомлений: для каждой категории пользователь включает или выключает
-- каналы — колокольчик (in_app) и почту (email). Строки нет — действуют значения по
-- умолчанию из notificationsdomain.DefaultChannels, поэтому новые категории не
-- требуют миграции данных.
CREATE TABLE core.notification_preferences (
    user_id  BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    category TEXT NOT NULL,
    in_app   BOOLEAN NOT NULL,
    email    BOOLEAN NOT NULL,
    PRIMARY KEY (user_id, category)
);

-- Журнал почтовых уведомлений: одна строка на (пользователь, ключ уведомления). Уникальность
-- — дедупликация: повторная доставка исходного события не шлёт второе письмо. Статус:
-- pending — поставлено в очередь, sent — отправлено, skipped — не отправлено (почта не
-- настроена на сервере, адрес не подтверждён, пользователь отключил письма), failed —
-- ошибка отправки после повторов. Пропущенное при ненастроенной почте не отправляется
-- задним числом, когда SMTP подключат.
CREATE TABLE core.email_deliveries (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    dedup_key  TEXT NOT NULL,
    kind       TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'skipped', 'failed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at    TIMESTAMPTZ,
    UNIQUE (user_id, dedup_key)
);
