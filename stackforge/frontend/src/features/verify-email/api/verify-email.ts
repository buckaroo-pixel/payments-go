"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface VerifyEmailResult {
  ok?: boolean;
  // alreadyVerified — почта уже подтверждена (письмо не отправлялось).
  alreadyVerified?: boolean;
  error?: string;
}

// Выслать письмо со ссылкой подтверждения ещё раз. Если SMTP на стенде не
// настроен, core-api всё равно отвечает успехом (письмо только в логе) —
// так же ведёт себя восстановление пароля.
export async function requestEmailVerification(): Promise<VerifyEmailResult> {
  const session = await requireSession();
  try {
    const res = await coreApiFetch<{ status: string }>("/auth/verify-email/request", {
      method: "POST",
      accessToken: session.accessToken,
      body: {},
    });
    if (res.status === "already_verified") {
      revalidatePath("/profile");
      return { alreadyVerified: true };
    }
    return { ok: true };
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось отправить письмо" };
  }
}

// Подтверждение по токену из письма — публичный эндпоинт, вход не нужен.
// Флаг email_verified в токене сессии обновится при следующем обновлении
// access-токена; экраны читают его из /me, так что профиль покажет
// подтверждение сразу.
export async function confirmEmail(token: string): Promise<VerifyEmailResult> {
  try {
    await coreApiFetch("/auth/verify-email/confirm", { method: "POST", body: { token } });
    revalidatePath("/profile");
    return { ok: true };
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось подтвердить почту" };
  }
}
