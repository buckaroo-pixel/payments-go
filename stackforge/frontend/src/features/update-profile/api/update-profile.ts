"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Me } from "@/entities/user";

export interface UpdateProfileState {
  me?: Me;
  error?: string;
}

export async function updateProfile(
  _prevState: UpdateProfileState,
  formData: FormData,
): Promise<UpdateProfileState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/me/profile`, {
      method: "PATCH",
      accessToken: session.accessToken,
      body: {
        nickname: String(formData.get("nickname") ?? ""),
        first_name: String(formData.get("first_name") ?? ""),
        last_name: String(formData.get("last_name") ?? ""),
        bio: String(formData.get("bio") ?? ""),
      },
    });
    // PATCH /me/profile отдаёт users.DTO без рейтинга — за полным профилем
    // (с рангом) идём отдельным вызовом /me, чтобы форма отрисовалась тем
    // же типом Me, что и остальной профиль.
    const me = await coreApiFetch<Me>("/me", { accessToken: session.accessToken });
    revalidatePath("/profile");
    revalidatePath(`/users/${encodeURIComponent(me.nickname)}`);
    return { me };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось обновить профиль" };
  }
}
