-- Хайлайты курса: короткие пункты для карточки витрины «Курсы» вместо полного
-- описания (coursesdomain.NormalizeHighlights: до 6 пунктов, каждый до 120 символов).
ALTER TABLE core.courses ADD COLUMN highlights TEXT[] NOT NULL DEFAULT '{}';
