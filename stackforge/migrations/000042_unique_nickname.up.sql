-- Никнейм становится вторым логином (вход по email или нику), поэтому он
-- уникален без учёта регистра и не содержит '@' — по нему вход отличает
-- email от ника. Существующие данные приводятся к правилу до создания
-- индекса: '@' → '_', слишком короткие — voin_<id>, дубли (без учёта
-- регистра) — первый по id сохраняет ник, остальным суффикс _<id>.
UPDATE core.users SET nickname = replace(nickname, '@', '_') WHERE nickname LIKE '%@%';
UPDATE core.users SET nickname = 'voin_' || id WHERE char_length(btrim(nickname)) < 3;

UPDATE core.users u
SET nickname = left(u.nickname, 24) || '_' || u.id
FROM (
  SELECT id, row_number() OVER (PARTITION BY lower(nickname) ORDER BY id) AS rn
  FROM core.users
) d
WHERE d.id = u.id AND d.rn > 1;

CREATE UNIQUE INDEX users_nickname_lower_key ON core.users (lower(nickname));

-- Строка без ника (прямой INSERT — сиды, тесты) получает случайный
-- уникальный, а не пустую строку: пустые конфликтовали бы с индексом.
ALTER TABLE core.users ALTER COLUMN nickname SET DEFAULT 'voin_' || substr(md5(random()::text), 1, 10);
