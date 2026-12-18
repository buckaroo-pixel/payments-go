"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface ChangeEmailState {
  ok?: boolean;
  error?: string;
  // Меняется на каждую отправку — форма по нему показывает тост и сбрасывается.
  at?: number;
}

/** Запросить смену почты: ссылка подтверждения уходит на новый адрес. */
export async function requestEmailChange(_prev: ChangeEmailState, formData: FormData): Promise<ChangeEmailState> {
  const at = Date.now();
  const newEmail = String(formData.get("new_email") ?? "").trim();
  const password = String(formData.get("password") ?? "");
  if (!newEmail || !password) return { error: "Укажите новую почту и текущий пароль", at };
  const session = await requireSession();
  try {
    await coreApiFetch("/me/email", { method: "POST", accessToken: session.accessToken, body: { new_email: newEmail, password } });
    revalidatePath("/profile");
    return { ok: true, at };
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось запросить смену почты", at };
  }
}

/** Отменить ожидающую смену: ссылка из письма перестаёт работать. */
export async function cancelEmailChange(): Promise<{ error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch("/me/email-change", { method: "DELETE", accessToken: session.accessToken });
    revalidatePath("/profile");
    return {};
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось отменить смену почты" };
  }
}

export interface ConfirmEmailChangeResult {
  ok?: boolean;
  email?: string;
  error?: string;
}

/** Подтверждение по токену из письма — публичный эндпоинт, вход не нужен. */
export async function confirmEmailChange(token: string): Promise<ConfirmEmailChangeResult> {
  try {
    const res = await coreApiFetch<{ email: string }>("/auth/email-change/confirm", { method: "POST", body: { token } });
    revalidatePath("/profile");
    return { ok: true, email: res.email };
  } catch (err) {
    return { error: err instanceof CoreApiError ? err.message : "Не удалось подтвердить смену почты" };
  }
}
