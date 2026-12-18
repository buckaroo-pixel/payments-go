"use server";

import { requireSession } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { listComments, type CommentList, type CommentSort } from "@/entities/comment";

// Страница веток обсуждения в выбранном порядке — порядок считает core-api,
// фронт только перерисовывает список. Без cursor — первая страница (смена
// сортировки), с cursor — следующая («Показать ещё»). Следующие страницы
// идут по снимку порядка первой (живёт 30 минут); истёк — core-api отвечает
// 409, и вместо следующей страницы приходит свежая первая с reset: список
// перечитывается целиком, а не показывается ошибка.
export async function loadComments(
  taskId: number,
  sort: CommentSort,
  cursor?: string,
): Promise<CommentList & { reset?: boolean }> {
  const session = await requireSession();
  try {
    return await listComments(session.accessToken, taskId, sort, cursor);
  } catch (err) {
    if (cursor && err instanceof CoreApiError && err.status === 409) {
      return { ...(await listComments(session.accessToken, taskId, sort)), reset: true };
    }
    throw err;
  }
}
