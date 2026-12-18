"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Duel } from "@/entities/duel";

export interface RespondState {
  duel?: Duel;
  error?: string;
}

async function respond(duelId: number, action: "accept" | "decline" | "cancel"): Promise<RespondState> {
  const session = await requireSession();
  try {
    const duel = await coreApiFetch<Duel>(`/duels/${duelId}/${action}`, {
      method: "POST",
      accessToken: session.accessToken,
    });
    revalidatePath("/duels");
    revalidatePath("/");
    return { duel };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось выполнить действие" };
  }
}

export async function acceptDuel(duelId: number, _prevState: RespondState): Promise<RespondState> {
  return respond(duelId, "accept");
}

export async function declineDuel(duelId: number, _prevState: RespondState): Promise<RespondState> {
  return respond(duelId, "decline");
}

export async function cancelDuel(duelId: number, _prevState: RespondState): Promise<RespondState> {
  return respond(duelId, "cancel");
}

// concedeDuel — капитуляция активной гонки: стоит ровно столько же, сколько
// поражение по таймеру (см. backend, duelscommand.Service.Concede,
// CLAUDE.md "Волна 2, Блок 1") — обычный переход дуэли, не отдельная
// сущность. revalidatePath("/duels/[id]") не годится (динамический сегмент,
// путь известен только вызывающей стороне) — сама комната дуэли обновляется
// через поллинг DuelRace, не через revalidate.
export async function concedeDuel(duelId: number, _prevState: RespondState): Promise<RespondState> {
  const session = await requireSession();
  try {
    const duel = await coreApiFetch<Duel>(`/duels/${duelId}/concede`, {
      method: "POST",
      accessToken: session.accessToken,
    });
    revalidatePath("/duels");
    revalidatePath("/");
    return { duel };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось сдаться" };
  }
}

export async function requestRematch(duelId: number, _prevState: RespondState): Promise<RespondState> {
  const session = await requireSession();
  try {
    const duel = await coreApiFetch<Duel>(`/duels/${duelId}/rematch`, {
      method: "POST",
      accessToken: session.accessToken,
    });
    revalidatePath("/duels");
    return { duel };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось предложить реванш" };
  }
}
