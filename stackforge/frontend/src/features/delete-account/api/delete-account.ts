"use server";

import { signOut } from "@/auth";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface DeleteAccountResult {
  error?: string;
}

// Удаление аккаунта по паролю. core-api удаляет пользователя и гасит все его
// сессии; здесь остаётся убрать сессию в браузере и увести на вход. Правила
// отказа (единственный админ, владелец потоков, неверный пароль) приходят
// понятным текстом от core-api.
export async function deleteAccount(password: string): Promise<DeleteAccountResult> {
  if (!password) return { error: "Введите пароль" };
  const session = await requireSession();
  try {
    await coreApiFetch("/me", { method: "DELETE", accessToken: session.accessToken, body: { password } });
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось удалить аккаунт" };
  }
  await signOut({ redirectTo: "/login" });
  return {};
}
