import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { AdminUser, AdminUserCard, OffsetPage } from "../model/admin-user";

// Страница пользователей админа: поиск по нику/почте/имени, фильтры роли и
// статуса, порядок — всё решает core-api, фронт рисует как пришло.
export function listAdminUsers(
  accessToken: string,
  params: { q?: string; role?: string; status?: string; sort?: string; cursor?: string },
) {
  return coreApiFetch<OffsetPage<AdminUser>>("/admin/user-directory", {
    accessToken,
    query: {
      q: params.q || undefined,
      role: params.role || undefined,
      status: params.status || undefined,
      sort: params.sort || undefined,
      cursor: params.cursor || undefined,
    },
  });
}

// Карточка пользователя для админа: профиль, статус, записи на курсы.
export function getAdminUserCard(accessToken: string, id: string | number) {
  return coreApiFetch<AdminUserCard>(`/admin/users/${id}`, { accessToken });
}
