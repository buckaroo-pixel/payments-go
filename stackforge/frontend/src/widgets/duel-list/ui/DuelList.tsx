import Link from "next/link";
import type { ReactNode } from "react";
import { Swords } from "lucide-react";
import { cn } from "cn";
import { UserAvatar } from "@/entities/avatar";
import { profileHref } from "@/entities/user";
import { duelModeLabel, duelStatusLabel, type DuelListItem } from "@/entities/duel";
import type { Page } from "@/shared/api";
import { EmptyState } from "@/shared/ui";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { DuelResponseButtons } from "@/features/respond-to-duel";

export function DuelList({ duels, currentUserId, emptyAction }: { duels: Page<DuelListItem>; currentUserId: number; emptyAction?: ReactNode }) {
  if (duels.items.length === 0) {
    return (
      <EmptyState
        icon={Swords}
        className="flex-[1_0_auto] justify-center md:min-h-0 md:flex-1"
        title="Дуэлей пока нет"
        description="Найдите пользователя по нику и выберите общую задачу — вызов появится здесь."
        action={emptyAction ?? (
          <Button variant="outline" asChild>
            <Link href="/leaderboard">Найти соперника</Link>
          </Button>
        )}
      />
    );
  }

  // На md+ блок занимает остаток высоты контейнера и прокручивается внутри
  // (страница целиком не растёт — нижний отступ контейнера остаётся прежним);
  // ниже md — растёт по содержимому.
  return (
    <div className="flex-[1_0_auto] overflow-hidden rounded-xl border bg-card md:min-h-0 md:flex-1 md:overflow-y-auto">
      <ul className="divide-y">
        {duels.items.map((d) => (
          <DuelRow key={d.id} duel={d} currentUserId={currentUserId} />
        ))}
      </ul>

      {duels.next_cursor && (
        <div className="border-t p-3 text-right">
          <Link href={`/duels?cursor=${duels.next_cursor}`} className="text-sm text-brand hover:opacity-80">
            Показать ещё →
          </Link>
        </div>
      )}
    </div>
  );
}

function DuelRow({ duel: d, currentUserId }: { duel: DuelListItem; currentUserId: number }) {
  const isChallenger = d.challenger_id === currentUserId;
  const opponentId = isChallenger ? d.opponent_id : d.challenger_id;
  const opponentName = isChallenger ? d.opponent_name : d.challenger_name;
  const opponentNickname = isChallenger ? d.opponent_nickname : d.challenger_nickname;
  const incoming = d.status === "pending" && !isChallenger;
  // Комната дуэли (widgets/duel-room) — только пока есть, что там смотреть:
  // сама гонка или уже разобранный итог.
  const roomHref = d.status === "active" || d.status === "finished" ? `/duels/${d.id}` : null;

  return (
    <li className={cn("flex flex-col gap-3 p-4 sm:flex-row sm:items-center", incoming && "bg-state-soft")}>
      <div className="flex min-w-0 flex-1 items-center gap-2">
        <UserAvatar userId={opponentId} />
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            {opponentNickname ? (
              <Link href={profileHref(opponentNickname)} className="truncate font-mono text-[14px] hover:text-brand hover:underline">
                @{opponentNickname}
              </Link>
            ) : (
              <span className="truncate font-mono text-[14px]">{opponentName}</span>
            )}
            <Badge variant="outline" className="font-mono text-[11px] font-normal">
              {duelModeLabel[d.mode]}
            </Badge>
          </div>
          <p className="mt-1 truncate text-[13px] text-muted-foreground">
            {isChallenger ? "вы вызвали" : "вызов вам"} ·{" "}
            {/* /missions/{id} — общий маршрут просмотра задачи по id, работает
                и для курсовых задач (см. views/task-detail). */}
            <Link href={`/missions/${d.task_id}`} className="text-foreground hover:text-brand">
              {d.task_title ?? `задача #${d.task_id}`}
            </Link>
          </p>
        </div>
      </div>

      <div className="flex items-center justify-between gap-4 pl-12 sm:justify-end sm:pl-0">
        <div className="flex flex-col items-start gap-0.5 sm:items-end">
          <DuelOutcome duel={d} currentUserId={currentUserId} />
          <LocalDateTime
            value={d.finished_at ?? d.started_at ?? d.created_at}
            options={{ day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }}
            className="font-mono text-[11.5px] text-muted-foreground"
          />
        </div>
        {d.status === "pending" && (
          <Button variant="outline" size="sm" asChild>
            <Link href={`/duels/${d.id}`}>Лобби →</Link>
          </Button>
        )}
        {roomHref ? (
          <Button variant="outline" size="sm" asChild>
            <Link href={roomHref}>{d.status === "active" ? "К гонке →" : "Разбор →"}</Link>
          </Button>
        ) : (
          <DuelResponseButtons duelId={d.id} canRespond={incoming} canCancel={d.status === "pending" && isChallenger} />
        )}
      </div>
    </li>
  );
}

// DuelOutcome — исход глазами зрителя: у завершённой — победа/поражение/ничья
// и изменение Эло (только у рейтинговой с победителем, считает сервер), у
// остальных — статус; «ждёт ответа» и «идёт гонка» — роль state.
function DuelOutcome({ duel: d, currentUserId }: { duel: DuelListItem; currentUserId: number }) {
  if (d.status === "finished") {
    const won = d.winner_id === currentUserId;
    const draw = d.winner_id === undefined;
    const delta = d.my_rating_delta;
    return (
      <span className={cn("font-mono text-[13px] font-bold", draw ? "text-muted-foreground" : won ? "text-success" : "text-destructive")}>
        {draw ? "ничья" : won ? "победа" : "поражение"}
        {delta !== undefined && (
          <span className="ml-1.5 font-normal">
            {delta > 0 ? "+" : delta < 0 ? "−" : ""}
            {Math.abs(delta)}
          </span>
        )}
      </span>
    );
  }
  const live = d.status === "active" || d.status === "pending";
  return (
    <span className={cn("flex items-center gap-1.5 font-mono text-[13px]", live ? "text-state" : "text-muted-foreground")}>
      {live && <span className="size-1.5 rounded-full bg-state" aria-hidden />}
      {duelStatusLabel[d.status]}
    </span>
  );
}
