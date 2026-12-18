"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Duel } from "@/entities/duel";

export interface ChallengeState {
  duel?: Duel;
  error?: string;
}

async function createChallenge(opponentId: number, formData: FormData): Promise<ChallengeState> {
  const taskId = Number(formData.get("task_id"));
  const mode = String(formData.get("mode") ?? "friendly");
  if (!opponentId) return { error: "выберите соперника" };
  if (!taskId) return { error: "выберите задачу" };

  const session = await requireSession();
  try {
    const duel = await coreApiFetch<Duel>("/duels", {
      method: "POST",
      accessToken: session.accessToken,
      body: { opponent_id: opponentId, task_id: taskId, mode },
    });
    revalidatePath("/duels");
    return { duel };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось отправить вызов" };
  }
}

// Сигнатура (opponentId, prevState, formData) — opponentId привязывается
// через .bind(null, opponentId) в клиентском компоненте (см. submit-code
// для того же приёма с taskId).
export async function challengeToDuel(
  opponentId: number,
  _prevState: ChallengeState,
  formData: FormData,
): Promise<ChallengeState> {
  return createChallenge(opponentId, formData);
}

export async function challengeSelectedUser(
  _prevState: ChallengeState,
  formData: FormData,
): Promise<ChallengeState> {
  return createChallenge(Number(formData.get("opponent_id")), formData);
}
