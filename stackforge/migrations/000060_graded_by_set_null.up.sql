-- Удаление аккаунта преподавателя не должно упираться в выставленные им
-- оценки: оценка остаётся, проверяющий становится неизвестным (NULL).
ALTER TABLE core.submissions DROP CONSTRAINT submissions_graded_by_fkey;
ALTER TABLE core.submissions
    ADD CONSTRAINT submissions_graded_by_fkey
    FOREIGN KEY (graded_by) REFERENCES core.users(id) ON DELETE SET NULL;
