"use server";

import { coreApiFetch, CoreApiError } from "@/shared/api";

export interface RequestDemoState {
  ok?: boolean;
  error?: string;
}

// Публичная форма лендинга: без сессии, лимит по IP на стороне core-api
// (IP браузера пробрасывает coreApiFetch). website — поле-ловушка для ботов.
export async function requestDemo(_prev: RequestDemoState, formData: FormData): Promise<RequestDemoState> {
  const field = (name: string) => String(formData.get(name) ?? "").trim();
  try {
    await coreApiFetch("/demo-requests", {
      method: "POST",
      body: {
        institution: field("institution"),
        contact_name: field("contact_name"),
        email: field("email"),
        phone: field("phone"),
        comment: field("comment"),
        website: field("website"),
      },
    });
    return { ok: true };
  } catch (err) {
    if (err instanceof CoreApiError) {
      return { error: err.status === 429 ? "Слишком много заявок с вашего адреса — попробуйте позже." : err.message };
    }
    return { error: "Не удалось отправить заявку — попробуйте ещё раз." };
  }
}
