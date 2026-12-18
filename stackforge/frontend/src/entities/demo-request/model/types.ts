export type DemoRequestState = "new" | "in_progress" | "closed";

export const DEMO_REQUEST_STATES: DemoRequestState[] = ["new", "in_progress", "closed"];

export const demoRequestStateLabel: Record<DemoRequestState, string> = {
  new: "новая",
  in_progress: "в работе",
  closed: "закрыта",
};

// Заявка вуза на демо с лендинга (GET /admin/demo-requests).
export interface DemoRequest {
  id: number;
  institution: string;
  contact_name: string;
  email: string;
  phone: string;
  comment: string;
  state: DemoRequestState;
  created_at: string;
  // Отправка в CRM: in_crm — сделка создана; crm_error — последняя ошибка.
  in_crm: boolean;
  crm_deal_id?: string;
  crm_sent_at?: string;
  crm_error: string;
}
