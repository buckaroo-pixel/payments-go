-- Подсказки-вопросы Stacky на пустом экране и в пустом чате. Контент
-- (как и база знаний) ведётся seed-файлом infra/seed/assistant_knowledge.sql:
-- правка списка — повторный прогон файла, не новая миграция. topic нужен,
-- чтобы набор из N подсказок был разнообразным (по одной из каждой темы), а
-- не четыре вопроса про одно и то же.
CREATE TABLE core.assistant_suggestions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    text TEXT NOT NULL UNIQUE,
    topic TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
