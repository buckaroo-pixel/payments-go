import { profileHref } from "@/entities/user/model/href";
import Link from "next/link";
import { Crown } from "lucide-react";
import { cn } from "cn";
import type { DuelsLeaderboard, DuelsLeaderboardEntry } from "@/entities/leaderboard";
import type { CurrentSeason } from "@/entities/season";
import { seasonMonth } from "@/entities/season";
import { UserAvatar } from "@/entities/avatar";
import { Card, CardContent, CardTitle } from "@/shared/ui/card";

// Мини-лидерборд на Главной — компактный список, не таблица: место, ник,
// ступень, Эло. Полная таблица с колонками живёт на /leaderboard; в карточку
// 330 px она не помещалась (ревью волны 2, п. 1). Топ-10 плюс своя строка,
// если она ниже.
const MEDAL = ["text-[#C08A1E] dark:text-[#E3B341]", "text-[#8B93A1] dark:text-[#B8BFCB]", "text-[#A76A32] dark:text-[#CD8C4F]"];

function Row({ e, showCrown }: { e: DuelsLeaderboardEntry; showCrown: boolean }) {
  return (
    <li className={cn("flex items-center gap-3 border-l-2 border-transparent px-4 py-2.5", e.is_me && "border-l-brand bg-brand-soft")}>
      <span className={cn("flex w-8 shrink-0 items-center gap-1 font-mono text-[13px]", e.is_me ? "font-bold text-brand" : "text-muted-foreground")}>
        {e.place}
        {showCrown && e.place <= 3 && <Crown className={cn("size-3", MEDAL[e.place - 1])} />}
      </span>
      <UserAvatar userId={e.user_id} />
      <Link href={profileHref(e.nickname)} className={cn("min-w-0 flex-1 truncate font-mono text-[13px] hover:text-brand hover:underline", e.is_me && "font-bold text-brand")}>
        @{e.nickname}
      </Link>
      <span className="w-12 shrink-0 text-right font-mono text-[11.5px] text-muted-foreground">{e.dan ? `${e.dan} дан` : ""}</span>
      <span className="w-12 shrink-0 text-right font-mono text-[13px]">{e.elo}</span>
    </li>
  );
}

export function LeaderboardMini({ duels, season }: { duels: DuelsLeaderboard; season: CurrentSeason }) {
  const meInTop = duels.me ? duels.items.some((i) => i.user_id === duels.me!.user_id) : false;
  const showCrown = duels.total >= 3;

  return (
    <Card>
      <div className="flex items-start justify-between gap-3 p-4 pb-3">
        <div>
          <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Лидерборд</CardTitle>
          <p className="mt-1 font-mono text-[11px] text-muted-foreground">
            {seasonMonth(season.period)} · ещё {season.days_left} дн.
          </p>
        </div>
        <Link href="/leaderboard" className="shrink-0 font-mono text-[11px] text-brand hover:opacity-80">
          все →
        </Link>
      </div>
      <CardContent className="p-0 pb-2">
        {duels.items.length === 0 ? (
          <p className="px-4 pb-2 text-[13px] text-muted-foreground">Сыграй рейтинговую дуэль, чтобы попасть в таблицу.</p>
        ) : (
          <ul className="border-t">
            {duels.items.map((e) => (
              <Row key={e.user_id} e={e} showCrown={showCrown} />
            ))}
            {duels.me && !meInTop && (
              <>
                <li aria-hidden className="border-t border-dashed" />
                <Row e={duels.me} showCrown={false} />
              </>
            )}
          </ul>
        )}
        {!duels.me && duels.items.length > 0 && (
          <p className="border-t px-4 pt-3 text-[12.5px] text-muted-foreground">Сыграй рейтинговую дуэль, чтобы попасть в таблицу.</p>
        )}
      </CardContent>
    </Card>
  );
}
