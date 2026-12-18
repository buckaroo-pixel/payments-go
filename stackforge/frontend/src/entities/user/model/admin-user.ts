export type UserRole = "student" | "teacher" | "admin";

export const USER_ROLES: UserRole[] = ["student", "teacher", "admin"];

export const userRoleLabel: Record<UserRole, string> = {
  student: "студент",
  teacher: "преподаватель",
  admin: "администратор",
};

// Статусы-фильтры списка (GET /admin/user-directory?status=).
export type UserStatus = "blocked" | "unverified" | "inactive";
export const USER_STATUSES: UserStatus[] = ["blocked", "unverified", "inactive"];
export const userStatusLabel: Record<UserStatus, string> = {
  blocked: "заблокированные",
  unverified: "почта не подтверждена",
  inactive: "не заходили 30 дней",
};

// Порядки списка (?sort=); первый — по умолчанию.
export type UserSort = "created" | "nickname" | "last_seen";
export const USER_SORTS: UserSort[] = ["created", "nickname", "last_seen"];
export const userSortLabel: Record<UserSort, string> = {
  created: "сначала новые",
  nickname: "по нику",
  last_seen: "недавно заходили",
};

// Строка списка пользователей админа (GET /admin/user-directory).
export interface AdminUser {
  id: number;
  email: string;
  nickname: string;
  first_name: string;
  last_name: string;
  display_name: string;
  role: UserRole;
  email_verified: boolean;
  created_at: string;
  // Последний заход; null — не заходил.
  last_seen_at: string | null;
  blocked_at: string | null;
  blocked_reason: string;
}

// Запись пользователя на курс в карточке (enrollment.ViewDTO).
export interface AdminUserEnrollment {
  id: number;
  course_id: number;
  course_slug: string;
  course_title: string;
  course_type: string;
  progress: number;
  completed_at: string | null;
  enrolled_at: string;
}

// GET /admin/users/{id}: профиль, статус и записи на курсы.
export interface AdminUserCard extends AdminUser {
  enrollments: AdminUserEnrollment[];
}

// Страница с курсором-смещением: next_cursor — непрозрачная строка.
export interface OffsetPage<T> {
  items: T[];
  limit: number;
  next_cursor?: string;
  total_count: number;
}
