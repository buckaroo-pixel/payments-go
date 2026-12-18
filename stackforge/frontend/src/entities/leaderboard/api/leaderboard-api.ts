import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { DojoLeaderboard, DuelsLeaderboard, LeaderboardEntry, LeaderboardScope } from "../model/types";

export function getLeaderboard(accessToken: string, courseId: string | number) {
  return coreApiFetch<LeaderboardEntry[]>(`/courses/${courseId}/leaderboard`, { accessToken });
}

export function getDuelsLeaderboard(accessToken: string, scope?: LeaderboardScope, limit?: number) {
  return coreApiFetch<DuelsLeaderboard>("/leaderboard/duels", { accessToken, query: { scope, limit } });
}

export function getDojoLeaderboard(accessToken: string, scope?: LeaderboardScope, limit?: number) {
  return coreApiFetch<DojoLeaderboard>("/leaderboard/dojo", { accessToken, query: { scope, limit } });
}
