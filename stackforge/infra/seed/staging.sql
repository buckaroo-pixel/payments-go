-- Демо-данные стейджинга: аккаунты всех ролей и минимальный набор контента,
-- чтобы пройти все экраны. Идемпотентно — повторный запуск ничего не
-- дублирует и не трогает существующие данные (ON CONFLICT DO NOTHING,
-- поиск по email/slug). Не миграция: схему не меняет, только данные, и
-- на прод не накатывается (см. .gitlab-ci.yml, seed:staging).
--
-- Пароль передаётся уже bcrypt-хешем (psql -v pw_hash=...), открытого пароля
-- в репозитории и в логах нет.

\set ON_ERROR_STOP on
BEGIN;

INSERT INTO core.users (email, password_hash, role, email_verified, nickname, first_name, last_name) VALUES
  ('demo.student@stackforge.test', :'pw_hash', 'student', true, 'demo_student', 'Студент', 'Демо'),
  ('demo.rival@stackforge.test',   :'pw_hash', 'student', true, 'demo_rival',   'Соперник', 'Демо'),
  ('demo.rival2@stackforge.test',  :'pw_hash', 'student', true, 'demo_rival2',  'Второй', 'Демо'),
  ('demo.fresh@stackforge.test',   :'pw_hash', 'student', true, 'demo_fresh',   'Новичок', 'Демо'),
  ('demo.teacher@stackforge.test', :'pw_hash', 'teacher', true, 'demo_teacher', 'Преподаватель', 'Демо'),
  ('demo.admin@stackforge.test',   :'pw_hash', 'admin',   true, 'demo_admin',   'Админ', 'Демо')
ON CONFLICT (email) DO NOTHING;

-- Курс с автопроверкой: теория, урок с проверенной задачей, урок с
-- непроверенной задачей (на ней админ проходит шлюз контрольных прогонов
-- через настоящий Judge0).
INSERT INTO core.courses (slug, title, description, type, state)
VALUES ('demo-python', 'Python: демо-курс', 'Демо-курс стейджинга: теория, задачи с автопроверкой, поток.', 'code_judge', 'live')
ON CONFLICT (slug) DO NOTHING;

INSERT INTO core.lessons (course_id, slug, title, theory, position)
SELECT c.id, v.slug, v.title, v.theory, v.pos
FROM core.courses c,
     (VALUES
       ('intro', 'Введение', 'Урок без задачи: только теория. Предпосылкой для следующих уроков не считается.', 1),
       ('sum', 'Сумма двух чисел', 'Считайте два целых числа из одной строки и выведите их сумму.', 2),
       ('max', 'Максимум из трёх', 'Считайте три целых числа и выведите наибольшее. Задача не проверена — пройдите на ней контрольные прогоны.', 3)
     ) AS v(slug, title, theory, pos)
WHERE c.slug = 'demo-python'
ON CONFLICT (course_id, slug) DO NOTHING;

INSERT INTO core.tasks (course_id, lesson_id, type, slug, title, description, difficulty, language_id, kyu_tier, verified_at)
SELECT c.id, l.id, 'code_judge', v.slug, v.title, v.descr, 'easy', 71, 10, v.verified
FROM core.courses c
JOIN core.lessons l ON l.course_id = c.id
JOIN (VALUES
       ('sum', 'demo-sum', 'Сумма двух чисел', 'На вход — два целых числа через пробел. Выведите их сумму.', now()),
       ('max', 'demo-max', 'Максимум из трёх', 'На вход — три целых числа через пробел. Выведите наибольшее.', NULL::timestamptz)
     ) AS v(lesson, slug, title, descr, verified) ON v.lesson = l.slug
WHERE c.slug = 'demo-python'
ON CONFLICT (course_id, slug) DO NOTHING;

-- Миссии вне курса — Практика, дуэли, «Задача на вырост» (тир выше 10 кю).
INSERT INTO core.tasks (course_id, type, slug, title, description, difficulty, language_id, kyu_tier, verified_at)
VALUES
  (NULL, 'code_judge', 'demo-mission-reverse', 'Разворот строки', 'Выведите строку задом наперёд.', 'easy', 71, 10, now()),
  (NULL, 'code_judge', 'demo-mission-words',   'Счётчик слов',    'Выведите число слов в строке.',   'easy', 71, 9,  now())
ON CONFLICT (slug) WHERE course_id IS NULL DO NOTHING;

-- Тест-кейсы добавляются только задачам, у которых их ещё нет.
INSERT INTO core.test_cases (task_id, input, expected_output, hidden)
SELECT t.id, v.input, v.output, v.hidden
FROM core.tasks t
JOIN (VALUES
       ('demo-sum', '1 2', '3', false), ('demo-sum', '-5 10', '5', true),
       ('demo-max', '1 7 3', '7', false), ('demo-max', '-1 -9 -4', '-1', true),
       ('demo-mission-reverse', 'abc', 'cba', false), ('demo-mission-reverse', 'дуэль', 'ьлэуд', true),
       ('demo-mission-words', 'раз два три', '3', false), ('demo-mission-words', 'одно', '1', true)
     ) AS v(slug, input, output, hidden) ON v.slug = t.slug
WHERE NOT EXISTS (SELECT 1 FROM core.test_cases tc WHERE tc.task_id = t.id);

-- Поток преподавателя на демо-курсе, студенты записаны и в потоке.
INSERT INTO core.groups (name, institution, term, course_id, owner_id)
SELECT 'Демо-поток', 'Демо-вуз', 'осень 2026', c.id, u.id
FROM core.courses c, core.users u
WHERE c.slug = 'demo-python' AND u.email = 'demo.teacher@stackforge.test'
  AND NOT EXISTS (SELECT 1 FROM core.groups g WHERE g.name = 'Демо-поток' AND g.course_id = c.id);

INSERT INTO core.enrollments (user_id, course_id)
SELECT u.id, c.id FROM core.users u, core.courses c
WHERE c.slug = 'demo-python' AND u.email IN ('demo.student@stackforge.test', 'demo.rival@stackforge.test', 'demo.rival2@stackforge.test')
ON CONFLICT (user_id, course_id) DO NOTHING;

INSERT INTO core.group_members (group_id, user_id)
SELECT g.id, u.id FROM core.groups g JOIN core.courses c ON c.id = g.course_id, core.users u
WHERE c.slug = 'demo-python' AND g.name = 'Демо-поток'
  AND u.email IN ('demo.student@stackforge.test', 'demo.rival@stackforge.test', 'demo.rival2@stackforge.test')
ON CONFLICT (group_id, user_id) DO NOTHING;

COMMIT;

SELECT email, role FROM core.users WHERE email LIKE '%@stackforge.test' ORDER BY role, email;
