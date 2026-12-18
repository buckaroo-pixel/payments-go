-- Журнал действий администраторов: пишет миддлвар по каждому успешному
-- изменяющему запросу под /admin/*. Актёр — SET NULL при удалении аккаунта,
-- запись остаётся (кто-то это сделал).
CREATE TABLE core.admin_audit_log (
    id          BIGSERIAL PRIMARY KEY,
    actor_id    BIGINT REFERENCES core.users (id) ON DELETE SET NULL,
    method      VARCHAR(8) NOT NULL,
    route       VARCHAR(200) NOT NULL,
    target_id   BIGINT,
    details     JSONB NOT NULL DEFAULT '{}'::jsonb,
    status      INT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX admin_audit_log_actor_idx ON core.admin_audit_log (actor_id, id DESC);
CREATE INDEX admin_audit_log_route_idx ON core.admin_audit_log (route, id DESC);
