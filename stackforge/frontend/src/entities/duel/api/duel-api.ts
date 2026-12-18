import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { DuelListItem, DuelRoom } from "../model/types";

export function listMyDuels(accessToken: string, cursor?: string) {
  return coreApiFetch<Page<DuelListItem>>("/duels/mine", { accessToken, query: { cursor } });
}

export function getDuel(accessToken: string, duelId: string | number) {
  return coreApiFetch<DuelRoom>(`/duels/${duelId}`, { accessToken });
}
