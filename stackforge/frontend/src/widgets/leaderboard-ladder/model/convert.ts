import type { DojoLeaderboardEntry, DuelsLeaderboardEntry } from "@/entities/leaderboard";
import type { LadderRow } from "../ui/Ladder";

// Единая конвертация записи лидерборда в строку лестницы — переиспользуется
// и полным лидербордом (widgets/leaderboard-board), и мини-версией на
// Главной (widgets/leaderboard-mini), чтобы не заводить второй маппинг тех
// же полей (см. CLAUDE.md, "один plural() на проект" — тот же принцип).
export function duelsToRow(e: DuelsLeaderboardEntry): LadderRow {
  return {
    place: e.place,
    userId: e.user_id,
    nickname: e.nickname,
    isMe: e.is_me,
    tier: e.dan ? `${e.dan} дан` : undefined,
    metric: String(e.elo),
    extra: `${e.wins} — ${e.losses}`,
    movement: e.movement,
  };
}

export function dojoToRow(e: DojoLeaderboardEntry): LadderRow {
  return {
    place: e.place,
    userId: e.user_id,
    nickname: e.nickname,
    isMe: e.is_me,
    tier: `${e.kyu} кю`,
    metric: String(e.points),
    extra: String(e.solved),
    movement: e.movement,
  };
}
