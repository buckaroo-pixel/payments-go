"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Submission } from "@/entities/submission";

export interface SubmitCodeState {
  submission?: Submission;
  error?: string;
}

// Сигнатура (taskId, prevState, formData) — сделана под useActionState:
// taskId привязывается через .bind(null, taskId) в клиентском компоненте,
// оставшиеся два аргумента — то, чего ждёт сам хук.
export async function submitCode(
  taskId: number,
  _prevState: SubmitCodeState,
  formData: FormData,
): Promise<SubmitCodeState> {
  const code = String(formData.get("code") ?? "");
  if (!code.trim()) {
    return { error: "код не может быть пустым" };
  }
  // dry_run — вторая кнопка той же формы ("Запустить тесты", см. Волна 2,
  // Блок 4): её name/value попадают в formData только когда сабмит вызвала
  // именно она, обычная "Отправить решение" этого поля не шлёт.
  const dryRun = formData.get("dry_run") === "true";
  // language_id — язык решения со страницы задачи; без него (урок, дуэль)
  // сервер берёт язык задачи.
  const languageRaw = formData.get("language_id");
  const languageId = languageRaw ? Number(languageRaw) : undefined;

  const session = await requireSession();
  try {
    const submission = await coreApiFetch<Submission>(`/tasks/${taskId}/submissions/code`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { code, language_id: languageId, dry_run: dryRun },
    });
    if (!dryRun) {
      revalidatePath("/courses");
      revalidatePath("/");
    }
    return { submission };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось отправить решение" };
  }
}
