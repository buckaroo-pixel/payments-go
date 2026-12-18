CREATE TABLE core.course_requests (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES core.groups(id) ON DELETE CASCADE,
    course_id BIGINT NOT NULL REFERENCES core.courses(id) ON DELETE CASCADE,
    author_id BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    body VARCHAR(2000) NOT NULL,
    state TEXT NOT NULL DEFAULT 'new' CHECK (state IN ('new', 'in_progress', 'closed')),
    claimed_by BIGINT REFERENCES core.users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX course_requests_state_idx ON core.course_requests (state, created_at DESC);
CREATE INDEX course_requests_group_idx ON core.course_requests (group_id, created_at DESC);
