"use server";

import { requireSession } from "@/shared/session";
import { listMissions, type CatalogFilter, type CatalogSort, type MissionsPage } from "@/entities/task";

// Следующая страница каталога миссий («Показать ещё»): тот же фильтр и
// порядок, что у первой страницы, курсор — из её next_cursor. Порядок и
// окно считает core-api, фронт только дописывает строки в конец.
export async function loadMoreMissions(params: CatalogFilter & { sort: CatalogSort; cursor: string }): Promise<MissionsPage> {
  const session = await requireSession();
  return listMissions(session.accessToken, params);
}

// Следующая страница каталога мастерской: без фильтров и порядка (по дате
// создания, как первая), курсор — из next_cursor предыдущей.
export async function loadMoreCatalog(cursor: string): Promise<MissionsPage> {
  const session = await requireSession();
  return listMissions(session.accessToken, { cursor });
}
