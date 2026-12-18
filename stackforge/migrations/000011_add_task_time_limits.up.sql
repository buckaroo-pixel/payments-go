-- cpu_time_limit (code_judge): секунды, поле Judge0 (cpu_time_limit) как
-- есть — нужен запас на сложные алгоритмические задачи, дефолт judge0.conf
-- рассчитан на простые случаи.
-- sandbox_ttl_minutes (ssh_sandbox): сколько живёт песочница студента для
-- конкретной задачи; NULL — дефолт платформы (см. SANDBOX_DEFAULT_TTL_MINUTES
-- в core-api). Реальное ограничение времени жизни контейнера соблюдает
-- orchestrator (см. sandbox.Sandbox.Reap), core-api только считает нужный
-- TTL и передаёт его при создании.
ALTER TABLE core.tasks ADD COLUMN cpu_time_limit DOUBLE PRECISION;
ALTER TABLE core.tasks ADD COLUMN sandbox_ttl_minutes INT;
