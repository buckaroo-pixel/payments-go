-- Пароль (bcrypt-хеш) и роль хранятся в core.users, JWT выпускает и
-- проверяет core-api. TRUNCATE — осознанно,
-- не побочный эффект: перенести существующие пароли пользователей неоткуда.
TRUNCATE TABLE core.users CASCADE;

ALTER TABLE core.users DROP COLUMN keycloak_sub;
ALTER TABLE core.users ADD COLUMN password_hash TEXT NOT NULL;
ALTER TABLE core.users ADD COLUMN role TEXT NOT NULL DEFAULT 'student'
    CHECK (role IN ('student', 'teacher', 'admin'));
