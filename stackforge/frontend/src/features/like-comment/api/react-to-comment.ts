"use server";

import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { CommentReactionState, CommentReactionValue } from "@/entities/comment";

// PUT — итоговая реакция, а не переключатель: null снимает любую, повтор
// ничего не меняет (сервер держит «нравится»/«не нравится»
// взаимоисключающими, реакции живут в Redis, см. backend comments).
export async function reactToComment(id: number, value: CommentReactionValue | null): Promise<CommentReactionState> {
  const session = await requireSession();
  return coreApiFetch<CommentReactionState>(`/comments/${id}/reaction`, {
    method: "PUT",
    accessToken: session.accessToken,
    body: { value },
  });
}
