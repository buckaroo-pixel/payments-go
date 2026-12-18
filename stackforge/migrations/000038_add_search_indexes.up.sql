-- Поиск по курсам и задачам (Волна 2, Блок 9): ILIKE '%q%' по названию и
-- описанию обслуживают триграммные GIN-индексы, а не полный перебор.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX courses_title_trgm_idx ON core.courses USING gin (title gin_trgm_ops);
CREATE INDEX courses_description_trgm_idx ON core.courses USING gin (description gin_trgm_ops);
CREATE INDEX tasks_title_trgm_idx ON core.tasks USING gin (title gin_trgm_ops);
CREATE INDEX tasks_description_trgm_idx ON core.tasks USING gin (description gin_trgm_ops);
