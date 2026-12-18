"use server";

import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface ReportBugState {
  ok?: boolean;
  error?: string;
}

// Баг-репорт вошедшего пользователя. Страницу и браузер присылает форма:
// без них разработчик не поймёт, где это случилось.
export async function reportBug(_prev: ReportBugState, formData: FormData): Promise<ReportBugState> {
  const session = await requireSession();
  const field = (name: string) => String(formData.get(name) ?? "");
  try {
    await coreApiFetch("/bug-reports", {
      method: "POST",
      accessToken: session.accessToken,
      body: { body: field("body"), page_path: field("page_path"), user_agent: field("user_agent") },
    });
    return { ok: true };
  } catch (err) {
    if (err instanceof CoreApiError) {
      return { error: err.status === 429 ? "Слишком много репортов за час — попробуйте позже." : err.message };
    }
    return { error: "Не удалось отправить — попробуйте ещё раз." };
  }
}
