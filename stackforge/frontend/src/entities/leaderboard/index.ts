export type {
  LeaderboardEntry,
  LeaderboardScope,
  DuelsLeaderboard,
  DuelsLeaderboardEntry,
  DojoLeaderboard,
  DojoLeaderboardEntry,
} from "./model/types";
export { getLeaderboard, getDuelsLeaderboard, getDojoLeaderboard } from "./api/leaderboard-api";
