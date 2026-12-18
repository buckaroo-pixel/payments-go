// Приглашение на курс (см. backend/core-api/internal/invites) — либо
// именное (email задан), либо ссылка-приглашение (email = null). Сырой
// токен возвращается только один раз, в ответе на создание — здесь его
// нет, это форма для чтения списка (GET /courses/{id}/invites).
// Фильтр списка приглашений (?state=): ждущие — рабочая часть экрана,
// все — история.
export type InviteFilter = "pending" | "all";

export interface Invite {
  id: number;
  course_id: number;
  email: string | null;
  expires_at: string;
  redeemed_at: string | null;
  created_at: string;
  // Многоразовая ссылка: по ней записываются многие; max_uses null — без
  // лимита; token есть только у неё (ссылку можно скопировать снова).
  multi_use: boolean;
  max_uses: number | null;
  uses_count: number;
  token?: string;
}
