"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Submission } from "@/entities/submission";

export interface TriggerCheckState {
  submission?: Submission;
  error?: string;
}

export async function triggerCheck(
  taskId: number,
  _prevState: TriggerCheckState,
  formData: FormData,
): Promise<TriggerCheckState> {
  // dry_run — вторая кнопка той же формы ("Запустить тесты", см. Волна 2,
  // Блок 4), тот же приём, что и у submit-code.
  const dryRun = formData.get("dry_run") === "true";
  const session = await requireSession();
  try {
    const submission = await coreApiFetch<Submission>(`/tasks/${taskId}/submissions/check`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { dry_run: dryRun },
    });
    if (!dryRun) {
      revalidatePath("/courses");
      revalidatePath("/");
    }
    return { submission };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "проверка не удалась" };
  }
}
