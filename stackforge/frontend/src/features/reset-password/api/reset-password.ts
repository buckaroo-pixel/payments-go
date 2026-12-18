"use server";

import { coreApiFetch, CoreApiError } from "@/shared/api";

export interface ResetPasswordResult {
  ok?: boolean;
  error?: string;
}

// Публичный эндпоинт core-api — токен одноразовый (см.
// internal/passwordreset), гасится сразу при первой попытке независимо от
// того, применился ли новый пароль.
export async function resetPassword(token: string, password: string): Promise<ResetPasswordResult> {
  try {
    await coreApiFetch("/auth/reset-password", { method: "POST", body: { token, password } });
    return { ok: true };
  } catch (err) {
    if (err instanceof CoreApiError) {
      return { error: err.message };
    }
    return { error: "не удалось сбросить пароль" };
  }
}
