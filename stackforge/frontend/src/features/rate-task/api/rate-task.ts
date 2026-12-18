"use server";

import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { ReactionValue, TaskReaction } from "@/entities/task";

// PUT /tasks/{id}/reaction — итоговая оценка задачи (null снимает), повтор
// ничего не меняет. Ответ — число «нравится» и своя оценка, без числа «не
// нравится».
export async function rateTask(taskId: number, value: ReactionValue | null): Promise<TaskReaction> {
  const session = await requireSession();
  return coreApiFetch<TaskReaction>(`/tasks/${taskId}/reaction`, {
    method: "PUT",
    accessToken: session.accessToken,
    body: { value },
  });
}
