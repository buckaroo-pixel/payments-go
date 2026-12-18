CREATE TABLE core.tags (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE core.task_tags (
    task_id BIGINT NOT NULL REFERENCES core.tasks(id) ON DELETE CASCADE,
    tag_id  BIGINT NOT NULL REFERENCES core.tags(id) ON DELETE CASCADE,
    PRIMARY KEY (task_id, tag_id)
);

CREATE INDEX task_tags_tag_id_idx ON core.task_tags (tag_id);
