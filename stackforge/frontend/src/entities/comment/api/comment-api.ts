import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { CommentList, CommentSort } from "../model/types";

// listComments — страница веток обсуждения; cursor — next_cursor прошлой
// страницы той же сортировки (без него — первая страница).
export function listComments(accessToken: string, taskId: string | number, sort?: CommentSort, cursor?: string) {
  return coreApiFetch<CommentList>(`/tasks/${taskId}/comments`, { accessToken, query: { sort, cursor } });
}
