export type BugReportState = "new" | "closed";

export const BUG_REPORT_STATES: BugReportState[] = ["new", "closed"];

export const bugReportStateLabel: Record<BugReportState, string> = {
  new: "новые",
  closed: "закрытые",
};

// Баг-репорт пользователя (GET /admin/bug-reports).
export interface BugReport {
  id: number;
  body: string;
  page_path: string;
  user_agent: string;
  state: BugReportState;
  // Пусто, если автор удалил аккаунт.
  nickname: string;
  email: string;
  created_at: string;
}
