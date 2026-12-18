-- Stacky — тьютор-ассистент платформы: треды (именованные диалоги) и
-- сообщения внутри них, плюс база знаний о платформе для pg_trgm-поиска
-- (как GET /search, см. миграцию 38 — расширение pg_trgm уже установлено).
-- Листовой модуль: ни на один домен не ссылается, кроме core.users.

CREATE TABLE core.assistant_threads (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    title TEXT NOT NULL DEFAULT 'Новый чат',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Список тредов пользователя — последняя активность сверху (не создание):
-- updated_at двигается на каждое сообщение (Thread.Touch).
CREATE INDEX assistant_threads_user_updated_idx
    ON core.assistant_threads (user_id, updated_at DESC, id DESC);

CREATE TABLE core.assistant_messages (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    thread_id BIGINT NOT NULL REFERENCES core.assistant_threads(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('user', 'assistant')),
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- История треда — тот же keyset-паттерн, что у core.notifications
-- (владелец, id DESC).
CREATE INDEX assistant_messages_thread_id_idx
    ON core.assistant_messages (thread_id, id DESC);

CREATE TABLE core.assistant_knowledge_chunks (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- UNIQUE — ради ON CONFLICT (title) в идемпотентном seed-файле
    -- (infra/seed/assistant_knowledge.sql): правка контента — это повторный
    -- прогон файла, не новая миграция.
    title TEXT NOT NULL UNIQUE,
    content TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- pg_trgm уже установлен миграцией 38 — только новые индексы.
CREATE INDEX assistant_knowledge_chunks_content_trgm_idx
    ON core.assistant_knowledge_chunks USING gin (content gin_trgm_ops);
CREATE INDEX assistant_knowledge_chunks_title_trgm_idx
    ON core.assistant_knowledge_chunks USING gin (title gin_trgm_ops);
