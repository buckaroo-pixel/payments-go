"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";

// Удалить свой комментарий или, для преподавателя/админа, любой — право
// проверяет core-api (comments.Service.Delete), здесь только вызов.
export async function deleteComment(commentId: number): Promise<{ error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch<undefined>(`/comments/${commentId}`, { method: "DELETE", accessToken: session.accessToken });
    revalidatePath("/missions");
    revalidatePath("/courses");
    return {};
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось удалить комментарий" };
  }
}
