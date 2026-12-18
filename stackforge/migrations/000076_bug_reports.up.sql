-- Баг-репорты от пользователей (кнопка с жучком в шапке): что случилось,
-- на какой странице и в каком браузере. Автор при удалении аккаунта не
-- теряет репорт — user_id становится NULL.
CREATE TABLE core.bug_reports (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT REFERENCES core.users (id) ON DELETE SET NULL,
    body VARCHAR(4000) NOT NULL,
    page_path VARCHAR(300) NOT NULL DEFAULT '',
    user_agent VARCHAR(300) NOT NULL DEFAULT '',
    state TEXT NOT NULL DEFAULT 'new' CHECK (state IN ('new', 'closed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX bug_reports_state_idx ON core.bug_reports (state, id DESC);
