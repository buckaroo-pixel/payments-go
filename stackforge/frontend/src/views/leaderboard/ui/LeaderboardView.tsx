import { requireSession } from "@/shared/session";
import { getDuelsLeaderboard, getDojoLeaderboard, type LeaderboardScope } from "@/entities/leaderboard";
import { getCurrentSeason, listPastSeasons } from "@/entities/season";
import { listDuelTasks } from "@/entities/task";
import { LeaderboardBoard } from "@/widgets/leaderboard-board";
import { PageContainer } from "@/shared/ui";

const DEFAULT_LIMIT = 50;

export async function LeaderboardView({ scope, limit }: { scope?: string; limit?: string }) {
  const session = await requireSession();
  const normalizedScope: LeaderboardScope = scope === "group" ? "group" : "all";
  const normalizedLimit = Number(limit) > 0 ? Number(limit) : DEFAULT_LIMIT;

  const [duels, dojo, season, pastSeasons, challengeTasks] = await Promise.all([
    getDuelsLeaderboard(session.accessToken, normalizedScope, normalizedLimit),
    getDojoLeaderboard(session.accessToken, normalizedScope, normalizedLimit),
    getCurrentSeason(session.accessToken),
    listPastSeasons(session.accessToken),
    listDuelTasks(session.accessToken),
  ]);

  return (
    <PageContainer>
      <LeaderboardBoard duels={duels} dojo={dojo} scope={normalizedScope} limit={normalizedLimit} season={season} pastSeasons={pastSeasons} challengeTasks={challengeTasks} />
    </PageContainer>
  );
}
