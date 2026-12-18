"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Submission } from "@/entities/submission";

export interface SubmitManualState {
  submission?: Submission;
  error?: string;
}

export async function submitManual(
  taskId: number,
  _prevState: SubmitManualState,
): Promise<SubmitManualState> {
  const session = await requireSession();
  try {
    const submission = await coreApiFetch<Submission>(`/tasks/${taskId}/submissions/manual`, {
      method: "POST",
      accessToken: session.accessToken,
    });
    revalidatePath("/courses");
    return { submission };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось отметить задачу" };
  }
}
