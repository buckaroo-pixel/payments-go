-- Аудитория курса: university — курс вуза (потоки, преподаватель, дедлайны, доступ
-- по приглашению), platform — наш собственный курс для самостоятельного
-- обучения (без потока и преподавателя, свой темп, продаётся). Все
-- существующие курсы — вузовские. Аудитория выбирается до публикации (после неё
-- её не меняют — у вузовского курса уже могут быть потоки).
-- price_rub — цена платформенного курса в рублях, 0 — бесплатный; у вузовского
-- всегда 0 (его покупает вуз, а не студент).
ALTER TABLE core.courses
    ADD COLUMN audience  TEXT NOT NULL DEFAULT 'university' CHECK (audience IN ('university', 'platform')),
    ADD COLUMN price_rub INTEGER NOT NULL DEFAULT 0 CHECK (price_rub >= 0),
    ADD CONSTRAINT courses_price_only_platform CHECK (audience = 'platform' OR price_rub = 0);
