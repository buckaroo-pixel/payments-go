"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

// Статус заявки только вперёд (new → in_progress → closed) — правило
// проверяет core-api, ошибку показываем как есть.
export async function setDemoRequestState(id: number, state: string): Promise<{ error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/admin/demo-requests/${id}`, { method: "PATCH", accessToken: session.accessToken, body: { state } });
    revalidatePath("/admin/demo-requests");
    return {};
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось сменить статус заявки" };
  }
}
