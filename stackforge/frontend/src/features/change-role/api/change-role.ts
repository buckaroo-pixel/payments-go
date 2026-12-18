"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface ChangeRoleResult {
  ok?: boolean;
  error?: string;
}

// Смена роли админом. Сам пользователь получит новую роль при следующем
// обновлении своего access-токена (не позже 15 минут) — перелогин не нужен.
export async function changeUserRole(userId: number, role: string): Promise<ChangeRoleResult> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/admin/users/${userId}/role`, {
      method: "PATCH",
      accessToken: session.accessToken,
      body: { role },
    });
    revalidatePath("/admin/users");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось сменить роль" };
  }
}
