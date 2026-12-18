-- Заказы: покупка платформенного курса через платёжного провайдера. Платёжные
-- записи не каскадятся: курс с заказами не удаляется (RESTRICT) — его архивируют,
-- а при удалении аккаунта заказ остаётся без владельца (SET NULL), как и положено
-- финансовому учёту.
CREATE TABLE core.orders (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id      BIGINT REFERENCES core.users(id) ON DELETE SET NULL,
    course_id    BIGINT NOT NULL REFERENCES core.courses(id) ON DELETE RESTRICT,
    amount_rub   INTEGER NOT NULL CHECK (amount_rub > 0),
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'failed', 'canceled')),
    provider     TEXT NOT NULL,
    provider_ref TEXT,
    checkout_url TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    paid_at      TIMESTAMPTZ
);
-- Последний заказ пользователя по курсу и повторное использование открытой оплаты.
CREATE INDEX orders_user_course_id_idx ON core.orders (user_id, course_id, id DESC);
-- Идентификатор оплаты у провайдера уникален в пределах провайдера.
CREATE UNIQUE INDEX orders_provider_ref_key ON core.orders (provider, provider_ref) WHERE provider_ref IS NOT NULL;
