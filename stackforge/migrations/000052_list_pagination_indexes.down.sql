CREATE INDEX IF NOT EXISTS groups_owner_id_idx ON core.groups (owner_id);
DROP INDEX IF EXISTS core.groups_owner_id_id_idx;
DROP INDEX IF EXISTS core.groups_institution_id_idx;

DROP INDEX IF EXISTS core.submissions_manual_review_id_idx;

CREATE INDEX IF NOT EXISTS demo_requests_state_idx ON core.demo_requests (state, created_at DESC);
DROP INDEX IF EXISTS core.demo_requests_state_id_idx;

CREATE INDEX IF NOT EXISTS course_requests_state_idx ON core.course_requests (state, created_at DESC);
CREATE INDEX IF NOT EXISTS course_requests_group_idx ON core.course_requests (group_id, created_at DESC);
DROP INDEX IF EXISTS core.course_requests_state_id_idx;
DROP INDEX IF EXISTS core.course_requests_group_id_id_idx;

CREATE INDEX IF NOT EXISTS course_invites_course_id_idx ON core.course_invites (course_id);
DROP INDEX IF EXISTS core.course_invites_course_id_id_idx;
