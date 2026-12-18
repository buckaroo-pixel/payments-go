-- Общая для code_judge и ssh_sandbox: сколько очков додзё даёт прохождение
-- задачи (см. backend/core-api/internal/tasks/task.go Difficulty.Points и
-- rank.Service) — сложная задача должна поднимать ранг заметно быстрее
-- простой, а не наравне с ней.
ALTER TABLE core.tasks ADD COLUMN difficulty TEXT NOT NULL DEFAULT 'medium'
    CHECK (difficulty IN ('easy', 'medium', 'hard', 'expert'));
ALTER TABLE core.tasks ALTER COLUMN difficulty DROP DEFAULT;
