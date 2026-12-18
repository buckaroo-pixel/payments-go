"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

// Ручная отправка заявки в CRM (повтор после ошибки). Уже отправленную
// core-api второй раз не шлёт. Ошибку CRM он записывает в заявку — после
// revalidate она видна в списке.
export async function sendDemoRequestToCRM(id: number): Promise<{ ok?: boolean; error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/admin/demo-requests/${id}/crm`, { method: "POST", accessToken: session.accessToken });
    revalidatePath("/admin/demo-requests");
    return { ok: true };
  } catch (err) {
    revalidatePath("/admin/demo-requests");
    if (err instanceof CoreApiError) {
      return { error: err.status === 502 ? "CRM не приняла заявку — причина в строке заявки" : err.message };
    }
    return { error: "Не удалось отправить заявку в CRM" };
  }
}
