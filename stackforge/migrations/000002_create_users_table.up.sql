CREATE TABLE core.users (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    keycloak_sub    UUID NOT NULL UNIQUE,
    email           TEXT NOT NULL,
    display_name    TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
