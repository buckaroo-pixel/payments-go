-- Мост WS<->PTY (см. orchestrator/internal/sandbox) один на весь
-- orchestrator, а не внутри каждого контейнера песочницы — резолв идёт по
-- sandbox_id (отдельная колонка), а не по ip:port конкретного контейнера.
ALTER TABLE core.sandbox_sessions DROP COLUMN address;
