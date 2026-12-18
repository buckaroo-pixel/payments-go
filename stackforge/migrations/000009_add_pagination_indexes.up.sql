-- Составные индексы под keyset-пагинацию списков, которые растут вместе с
-- использованием платформы (история сабмитов, очередь на проверку, ростер
-- курса). id — ведущая колонка в паре с фильтром, id DESC — вторая, чтобы
-- один и тот же индекс закрывал и WHERE, и ORDER BY, и разбивку по курсору
-- (id < $cursor) без сортировки по факту в плане запроса.
CREATE INDEX submissions_user_id_id_idx ON core.submissions (user_id, id DESC);
CREATE INDEX submissions_task_id_id_idx ON core.submissions (task_id, id DESC);
CREATE INDEX enrollments_course_id_id_idx ON core.enrollments (course_id, id DESC);
