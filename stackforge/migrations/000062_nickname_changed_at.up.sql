-- Когда пользователь менял ник в последний раз: ник можно менять раз в 30 дней
-- (usersdomain.NicknameChangeInterval). NULL — не менял, первая смена свободна.
ALTER TABLE core.users ADD COLUMN nickname_changed_at TIMESTAMPTZ;
