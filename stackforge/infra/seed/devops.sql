-- Import only the course and lesson. Preserve subsequent edits in the admin UI.
WITH imported AS (
  INSERT INTO core.courses (slug, title, description, type, state, audience, price_rub)
  VALUES (
    'devops', 'DevOps с нуля',
    'От первого контейнера до автоматического развёртывания приложения. Изучите Docker, CI/CD и мониторинг.',
    'ssh_sandbox', 'live', 'platform', 4900
  )
  ON CONFLICT (slug) DO NOTHING
  RETURNING id
)
INSERT INTO core.lessons (course_id, slug, title, theory, position, state)
SELECT id, 'docker', 'Первый контейнер',
       'Образ содержит приложение и его зависимости. Контейнер — запущенный экземпляр образа. Команда `docker ps` показывает запущенные контейнеры.',
       1, 'published'
FROM imported;
