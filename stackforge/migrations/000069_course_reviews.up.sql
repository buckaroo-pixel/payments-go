-- Отзывы студентов о платформенных курсах: оценка 1..5 и текст. Один отзыв на
-- пару (курс, студент) — повторная отправка правит его. id нужен для keyset-
-- пагинации (новые сверху), правка порядок не меняет.
CREATE TABLE core.course_reviews (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    course_id  BIGINT NOT NULL REFERENCES core.courses(id) ON DELETE CASCADE,
    user_id    BIGINT NOT NULL REFERENCES core.users(id) ON DELETE CASCADE,
    rating     SMALLINT NOT NULL CHECK (rating BETWEEN 1 AND 5),
    body       TEXT NOT NULL DEFAULT '' CHECK (char_length(body) <= 2000),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (course_id, user_id)
);
CREATE INDEX course_reviews_course_id_id_idx ON core.course_reviews (course_id, id DESC);
