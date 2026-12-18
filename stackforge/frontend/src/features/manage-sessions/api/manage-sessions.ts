"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface SessionActionResult {
  error?: string;
  revoked?: number;
}

function message(err: unknown, fallback: string) {
  return err instanceof CoreApiError ? err.message : fallback;
}

/** Завершить сессию на другом устройстве. */
export async function revokeSessionAction(sessionId: string): Promise<SessionActionResult> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/me/sessions/${encodeURIComponent(sessionId)}`, { method: "DELETE", accessToken: session.accessToken });
    revalidatePath("/profile");
    return {};
  } catch (err) {
    return { error: message(err, "не удалось завершить сессию") };
  }
}

/** «Выйти на всех других устройствах» — текущая сессия остаётся. */
export async function revokeOtherSessionsAction(): Promise<SessionActionResult> {
  const session = await requireSession();
  try {
    const res = await coreApiFetch<{ revoked: number }>("/me/sessions/revoke-others", {
      method: "POST",
      accessToken: session.accessToken,
    });
    revalidatePath("/profile");
    return { revoked: res.revoked };
  } catch (err) {
    return { error: message(err, "не удалось завершить сессии") };
  }
}
