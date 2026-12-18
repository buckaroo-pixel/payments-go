-- Заявки вуза на демо с лендинга (публичная форма, без входа). Хранятся у
-- нас, даже когда CRM недоступна: отправка в CRM — отдельный подписчик на
-- событие demorequests.DemoRequested, заявка не теряется.
CREATE TABLE core.demo_requests (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    institution VARCHAR(200) NOT NULL,
    contact_name VARCHAR(120) NOT NULL,
    email VARCHAR(254) NOT NULL,
    phone VARCHAR(40) NOT NULL DEFAULT '',
    comment VARCHAR(2000) NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'new' CHECK (state IN ('new', 'in_progress', 'closed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX demo_requests_state_idx ON core.demo_requests (state, created_at DESC);
