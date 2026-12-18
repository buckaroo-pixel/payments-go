import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { Invite, InviteFilter } from "../model/types";

// Страница приглашений курса, свежие сверху: state=pending (по умолчанию
// на сервере) — только ждущие, all — вся история с погашенными и истёкшими.
export function listCourseInvites(
  accessToken: string,
  courseId: string | number,
  { state, cursor, limit }: { state?: InviteFilter; cursor?: string; limit?: number } = {},
) {
  return coreApiFetch<Page<Invite>>(`/courses/${courseId}/invites`, {
    accessToken,
    query: { state, cursor, limit },
  });
}
