-- Отправка заявки в CRM (WayCRM, POST /api/v1/leads): CRM на каждый вызов
-- создаёт новую сделку, поэтому ответ сохраняется здесь и повторно заявка
-- не отправляется. crm_error — последняя ошибка отправки (пусто — не было).
ALTER TABLE core.demo_requests
    ADD COLUMN crm_deal_id TEXT,
    ADD COLUMN crm_contact_id TEXT,
    ADD COLUMN crm_synced_at TIMESTAMPTZ,
    ADD COLUMN crm_error TEXT NOT NULL DEFAULT '';
