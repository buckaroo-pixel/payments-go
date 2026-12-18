export type OpsAlertKind = "no_checker" | "low_success_rate";

export interface OpsCatalogAlert {
  task_id: number;
  title: string;
  kind: OpsAlertKind;
  detail: string;
}

export interface OpsGroup {
  id: number;
  name: string;
  institution: string;
  course_title: string;
  average_progress: number;
  attention_count: number;
}

// GET /admin/ops. catalog_alerts — не больше 20 тревог (сначала no_checker),
// catalog_alerts_total/no_checker_count — итоги по всему каталогу. groups —
// страница потоков по убыванию id (?cursor=), groups_total — сколько их всего,
// groups_next_cursor — курсор следующей страницы, если она есть.
export interface OpsOverview {
  courses_in_work: number;
  institutions: number;
  catalog_tasks: number;
  catalog_alerts: OpsCatalogAlert[];
  catalog_alerts_total: number;
  no_checker_count: number;
  groups: OpsGroup[];
  groups_total: number;
  groups_next_cursor?: number;
}

export interface PlatformStats {
  users_total: number;
  new_users_7d: number;
  active_users_7d: number;
  submissions_7d: number;
  passed_7d: number;
  enrollments_7d: number;
  paid_orders_30d: number;
  revenue_rub_30d: number;
  completed_courses_7d: number;
}
