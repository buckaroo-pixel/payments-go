"use server";

import { coreApiFetch, CoreApiError } from "@/shared/api";

export interface RegisterResult {
  ok?: boolean;
  error?: string;
}

// Публичный эндпоинт core-api (без сессии — пользователь ещё не залогинен),
// см. backend/core-api/internal/authhttp/http.go. Сам вход после успешной регистрации —
// отдельным клиентским вызовом signIn("credentials", ...) в RegisterForm.
export async function registerAccount(
  email: string,
  nickname: string,
  firstName: string,
  lastName: string,
  password: string,
): Promise<RegisterResult> {
  try {
    await coreApiFetch("/auth/register", { method: "POST", body: { email, nickname, first_name: firstName, last_name: lastName, password } });
    return { ok: true };
  } catch (err) {
    if (err instanceof CoreApiError) {
      return { error: err.message };
    }
    return { error: "не удалось зарегистрироваться" };
  }
}
