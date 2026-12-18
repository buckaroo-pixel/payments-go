-- Имя тега не содержит запятой: фильтр каталога принимает несколько тегов
-- через запятую (?tags=a,b), и тег с запятой в нём не выбрать. Прежние
-- теги с запятой (если есть) переименовываются — запятые становятся
-- дефисами, как пробелы в tasksdomain.NormalizeTags; если такое имя уже
-- занято, задачи переходят на существующий тег, а старый удаляется.
INSERT INTO core.task_tags (task_id, tag_id)
SELECT tt.task_id, existing.id
FROM core.task_tags tt
JOIN core.tags old ON old.id = tt.tag_id AND old.name LIKE '%,%'
JOIN core.tags existing ON existing.name = replace(old.name, ',', '-')
ON CONFLICT DO NOTHING;

DELETE FROM core.tags old
WHERE old.name LIKE '%,%'
  AND EXISTS (SELECT 1 FROM core.tags e WHERE e.name = replace(old.name, ',', '-'));

UPDATE core.tags SET name = replace(name, ',', '-') WHERE name LIKE '%,%';

ALTER TABLE core.tags ADD CONSTRAINT tags_name_no_comma CHECK (position(',' IN name) = 0);
