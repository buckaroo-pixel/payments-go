import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { OpsOverview, PlatformStats } from "../model/types";

export function getOpsOverview(accessToken: string, cursor?: string) {
  return coreApiFetch<OpsOverview>("/admin/ops", { accessToken, query: { cursor } });
}

// Сводка платформы за 7/30 суток для «Обзора» админа.
export function getPlatformStats(accessToken: string) {
  return coreApiFetch<PlatformStats>("/admin/platform-stats", { accessToken });
}
