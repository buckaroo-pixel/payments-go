"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { SandboxSession } from "@/entities/sandbox-session";

// Start идемпотентен на стороне core-api (переиспользует уже живую
// песочницу) — вызывать его можно смело при каждом входе на страницу
// задачи, отдельный "уже запущена?" эндпоинт не нужен.
export async function startSandbox(taskId: number): Promise<SandboxSession> {
  const session = await requireSession();
  const sandbox = await coreApiFetch<SandboxSession>(`/tasks/${taskId}/sandbox`, {
    method: "POST",
    accessToken: session.accessToken,
  });
  revalidatePath("/courses");
  return sandbox;
}

export async function stopSandbox(taskId: number): Promise<void> {
  const session = await requireSession();
  await coreApiFetch(`/tasks/${taskId}/sandbox`, {
    method: "DELETE",
    accessToken: session.accessToken,
  });
  revalidatePath("/courses");
}
