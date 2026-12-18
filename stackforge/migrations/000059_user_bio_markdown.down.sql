-- Откат: слишком длинные «о себе» обрезаются до прежних 200 символов.
UPDATE core.users SET bio = left(bio, 200) WHERE char_length(bio) > 200;
ALTER TABLE core.users DROP CONSTRAINT users_bio_length;
ALTER TABLE core.users ADD CONSTRAINT users_bio_length CHECK (char_length(bio) <= 200);
