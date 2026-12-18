"use server";

import { coreApiFetch, CoreApiError } from "@/shared/api";

export interface ForgotPasswordResult {
  ok?: boolean;
  error?: string;
}

// Публичный эндпоинт core-api — всегда отвечает 200 независимо от того,
// зарегистрирован ли email (см. internal/httpapi/password_reset.go), чтобы
// нельзя было перебором узнать, какие адреса существуют.
export async function forgotPassword(email: string): Promise<ForgotPasswordResult> {
  try {
    await coreApiFetch("/auth/forgot-password", { method: "POST", body: { email } });
    return { ok: true };
  } catch (err) {
    if (err instanceof CoreApiError) {
      return { error: err.message };
    }
    return { error: "не удалось отправить запрос" };
  }
}
