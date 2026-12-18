import Link from "next/link";
import { profileHref } from "@/entities/user";
import type { LeaderboardEntry } from "@/entities/leaderboard";
import type { Task } from "@/entities/task";
import { ChallengeButton } from "@/features/challenge-to-duel";

export function LeaderboardWidget({
  entries,
  currentUserId,
  tasks,
}: {
  entries: LeaderboardEntry[];
  // currentUserId/tasks — нужны, только чтобы предложить "Вызвать" рядом с
  // чужими строками; без них (например, для лидерборда без карточки вызова
  // где-то ещё) кнопка просто не показывается.
  currentUserId?: number;
  tasks?: Task[];
}) {
  if (entries.length === 0) {
    return <p className="text-muted-foreground">Пока никто не набрал прогресс.</p>;
  }

  return (
    <ol className="flex flex-col gap-1 rounded-lg border border-border bg-surface p-2">
      {entries.map((entry) => (
        <li key={entry.user_id} className="flex items-center justify-between gap-3 rounded-md px-3 py-2 text-sm">
          <span className="flex items-center gap-3">
            <span className="font-mono text-muted-foreground">{entry.rank}</span>
            <Link href={profileHref(entry.nickname)} className="font-mono hover:text-brand hover:underline">
              @{entry.nickname}
            </Link>
          </span>
          <span className="flex items-center gap-3">
            <span className="font-mono text-xs text-muted-foreground">{entry.progress}%</span>
            {tasks && currentUserId !== undefined && entry.user_id !== currentUserId && (
              <ChallengeButton opponentId={entry.user_id} opponentNickname={entry.nickname} tasks={tasks} />
            )}
          </span>
        </li>
      ))}
    </ol>
  );
}
