"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { CommentReply, CommentThread } from "@/entities/comment";

export interface LeaveCommentState {
  // comment — корень ветки (CommentThread, с пустыми ответами) или ответ
  // (CommentReply с parent_id) — так же, как сервер отдаёт их в списке.
  comment?: CommentThread | CommentReply;
  error?: string;
}

// Сигнатура (taskId, prevState, formData) — taskId привязывается через
// .bind(null, taskId) в клиентском компоненте (см. submit-code для того же
// приёма). parent_id в форме — ответ на комментарий (сервер крепит ответ на
// ответ к корню ветки).
export async function leaveComment(
  taskId: number,
  _prevState: LeaveCommentState,
  formData: FormData,
): Promise<LeaveCommentState> {
  const submissionId = Number(formData.get("submission_id"));
  const text = String(formData.get("text") ?? "").trim();
  const parentRaw = formData.get("parent_id");
  const parentId = parentRaw ? Number(parentRaw) : undefined;
  if (!submissionId || !text) {
    return { error: "выберите решение и напишите текст комментария" };
  }

  const session = await requireSession();
  try {
    const comment = await coreApiFetch<CommentThread | CommentReply>(`/tasks/${taskId}/comments`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { submission_id: submissionId, text, parent_id: parentId },
    });
    revalidatePath(`/missions/${taskId}`);
    revalidatePath("/courses");
    return { comment };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось оставить комментарий" };
  }
}
