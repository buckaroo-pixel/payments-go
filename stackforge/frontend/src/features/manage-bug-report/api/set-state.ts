"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

// Закрыть репорт или вернуть его в новые (переход свободен в обе стороны).
export async function setBugReportState(id: number, state: "new" | "closed"): Promise<{ error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/admin/bug-reports/${id}`, { method: "PATCH", accessToken: session.accessToken, body: { state } });
    revalidatePath("/admin/bug-reports");
    return {};
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось сменить статус репорта" };
  }
}
