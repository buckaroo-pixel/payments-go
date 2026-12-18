export type AuditSection = "users" | "orders" | "courses" | "demo-requests" | "bug-reports" | "course-requests";

export const AUDIT_SECTIONS: AuditSection[] = ["users", "orders", "courses", "demo-requests", "bug-reports", "course-requests"];

export const auditSectionLabel: Record<AuditSection, string> = {
  users: "пользователи",
  orders: "заказы",
  courses: "курсы",
  "demo-requests": "заявки на демо",
  "bug-reports": "баг-репорты",
  "course-requests": "правки курсов",
};

export interface AuditEntry {
  id: number;
  actor_id: number | null;
  actor_nickname: string;
  method: string;
  route: string;
  /** Человекочитаемое действие — собирает сервер. */
  action: string;
  target_kind: string;
  target_id: number | null;
  /** Безопасные поля тела запроса: role, state, reason, course_id, login, logins_count… */
  details: Record<string, string | number | boolean>;
  created_at: string;
}
