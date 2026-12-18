-- Индексы под keyset-пагинацию списков, которые раньше отдавались целиком
-- (приглашения курса, заявки на правку курса и на демо, очередь ручной
-- проверки потока, потоки). Курсор — id, поэтому id идёт в индексе сразу
-- за фильтром: один индекс закрывает и WHERE, и ORDER BY, и (id < $cursor).
-- Старые индексы по (…, created_at DESC) заменяются: порядок списков теперь
-- по id, count(*) по тому же фильтру обслуживает новый индекс.
CREATE INDEX course_invites_course_id_id_idx ON core.course_invites (course_id, id DESC);
DROP INDEX IF EXISTS core.course_invites_course_id_idx;

CREATE INDEX course_requests_state_id_idx ON core.course_requests (state, id DESC);
CREATE INDEX course_requests_group_id_id_idx ON core.course_requests (group_id, id DESC);
DROP INDEX IF EXISTS core.course_requests_state_idx;
DROP INDEX IF EXISTS core.course_requests_group_idx;

CREATE INDEX demo_requests_state_id_idx ON core.demo_requests (state, id DESC);
DROP INDEX IF EXISTS core.demo_requests_state_idx;

-- Очередь ручной проверки: ждущих сабмитов на фоне всей истории единицы,
-- частичный индекс держит только их — в порядке очереди (старые первыми).
CREATE INDEX submissions_manual_review_id_idx ON core.submissions (id)
    WHERE status = 'manual_review' AND NOT dry_run;

CREATE INDEX groups_institution_id_idx ON core.groups (institution, id);
CREATE INDEX groups_owner_id_id_idx ON core.groups (owner_id, id);
DROP INDEX IF EXISTS core.groups_owner_id_idx;
