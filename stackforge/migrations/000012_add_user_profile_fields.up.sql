-- display_name существовал с самого начала, но ничем не заполнялся и нигде
-- не редактировался — по факту мёртвая колонка. Переиспользуем его под
-- никнейм: публичный хэндл в комментариях/дуэлях/лидерборде, чисто
-- отображаемый — НЕ уникальный, дубли допустимы (логином не является).
ALTER TABLE core.users RENAME COLUMN display_name TO nickname;
UPDATE core.users SET nickname = 'voin_' || id WHERE nickname = '';

ALTER TABLE core.users ADD COLUMN first_name TEXT NOT NULL DEFAULT '';
ALTER TABLE core.users ADD COLUMN last_name TEXT NOT NULL DEFAULT '';

-- Логином платформы становится email — уникальный идентификатор входа
-- (в отличие от nickname/first_name/last_name).
ALTER TABLE core.users ADD CONSTRAINT users_email_key UNIQUE (email);

-- Отражает email_verified из Keycloak claim, синхронизируется при каждом
-- входе вместе с email (см. UserService.EnsureBySub). Сам процесс
-- подтверждения (SMTP, письмо со ссылкой) настраивается на стороне
-- Keycloak (Realm Settings -> Email, Required Actions -> Verify Email) —
-- когда до этого дойдём, менять здесь ничего не придётся: колонка и чтение
-- claim'а уже готовы, останется только включить сам SMTP в Keycloak.
ALTER TABLE core.users ADD COLUMN email_verified BOOLEAN NOT NULL DEFAULT false;
