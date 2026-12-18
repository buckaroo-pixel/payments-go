DROP TABLE core.course_invite_uses; ALTER TABLE core.course_invites DROP CONSTRAINT course_invites_multi_use_is_link, DROP COLUMN uses_count, DROP COLUMN max_uses, DROP COLUMN multi_use;
