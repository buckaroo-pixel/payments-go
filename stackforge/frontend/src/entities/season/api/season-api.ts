import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { CurrentSeason, PastSeason } from "../model/types";

export function getCurrentSeason(accessToken: string) {
  return coreApiFetch<CurrentSeason>("/seasons/current", { accessToken });
}

export function listPastSeasons(accessToken: string) {
  return coreApiFetch<PastSeason[]>("/seasons/past", { accessToken });
}
