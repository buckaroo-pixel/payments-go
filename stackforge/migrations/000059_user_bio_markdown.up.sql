-- «О себе» на профиле — Markdown до 2000 символов (usersdomain.MaxBioLength),
-- а не одна строка до 200: предел в CHECK расширяется.
ALTER TABLE core.users DROP CONSTRAINT users_bio_length;
ALTER TABLE core.users ADD CONSTRAINT users_bio_length CHECK (char_length(bio) <= 2000);
