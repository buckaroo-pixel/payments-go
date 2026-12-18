-- Состояние урока: draft — скрыт от студентов и преподавателей (виден только
-- admin), published — виден. Нужен, чтобы дописывать урок в идущем курсе, не
-- показывая недоделанное и не меняя прогресс записанных студентов. Все
-- существующие уроки — опубликованные.
ALTER TABLE core.lessons
    ADD COLUMN state TEXT NOT NULL DEFAULT 'published' CHECK (state IN ('draft', 'published'));
