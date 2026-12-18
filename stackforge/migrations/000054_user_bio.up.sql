-- «О себе» на публичном профиле: одна строка до 200 символов
-- (usersdomain.MaxBioLength), пустая строка — не заполнено.
ALTER TABLE core.users
    ADD COLUMN bio text NOT NULL DEFAULT ''
        CONSTRAINT users_bio_length CHECK (char_length(bio) <= 200);
