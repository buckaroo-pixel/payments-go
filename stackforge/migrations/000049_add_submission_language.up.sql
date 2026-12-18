-- Язык решения: задача задаёт язык по умолчанию (tasks.language_id), но
-- тесты — stdin/stdout, поэтому решение можно прислать на любом языке из
-- белого списка (submissionsdomain.Languages). NULL — сабмиты до этой
-- миграции и сабмиты без кода (песочница): считается язык задачи.
ALTER TABLE core.submissions ADD COLUMN language_id INT;
