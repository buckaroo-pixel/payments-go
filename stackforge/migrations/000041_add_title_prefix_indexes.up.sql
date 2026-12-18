-- Префиксный/точный поиск по названию (первая ступень кандидатов поиска):
-- btree по lower(title) с text_pattern_ops отвечает на LIKE 'q%' без
-- триграммного индекса, у которого на таком запросе много ложных попаданий.
CREATE INDEX courses_title_prefix_idx ON core.courses (lower(title) text_pattern_ops);
CREATE INDEX tasks_title_prefix_idx ON core.tasks (lower(title) text_pattern_ops);
