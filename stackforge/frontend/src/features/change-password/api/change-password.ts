"use server";

import { updateSession } from "@/auth";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface ChangePasswordState {
  ok?: boolean;
  error?: string;
  // Меняется на каждую отправку — форма по нему сбрасывается/показывает тост
  // даже при двух одинаковых исходах подряд.
  at?: number;
}

interface TokenPair {
  access_token: string;
  refresh_token: string;
  expires_at: number;
  roles: string[];
}

// Смена пароля из профиля. core-api отзывает все refresh-токены
// пользователя (другие браузеры вылетят на вход при следующем обновлении
// токена) и отдаёт этой сессии новую пару — её кладём в сессию сразу, иначе
// и текущая сессия выпала бы через 15 минут.
export async function changePassword(_prev: ChangePasswordState, formData: FormData): Promise<ChangePasswordState> {
  const current = String(formData.get("current_password") ?? "");
  const next = String(formData.get("new_password") ?? "");
  const confirm = String(formData.get("confirm_password") ?? "");
  const at = Date.now();

  if (!current || !next) {
    return { error: "Заполните текущий и новый пароль", at };
  }
  if (next !== confirm) {
    return { error: "Новый пароль и повтор не совпадают", at };
  }

  const session = await requireSession();
  try {
    const tokens = await coreApiFetch<TokenPair>("/me/password", {
      method: "POST",
      accessToken: session.accessToken,
      body: { current_password: current, new_password: next },
    });
    await updateSession({ rotatedTokens: tokens });
    return { ok: true, at };
  } catch (err) {
    if (err instanceof CoreApiError) {
      return { error: err.message, at };
    }
    return { error: "Не удалось сменить пароль", at };
  }
}
