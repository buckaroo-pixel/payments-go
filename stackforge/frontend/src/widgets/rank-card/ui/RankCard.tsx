import { cn } from "cn";
import type { Dan, Rank } from "@/entities/rank";
import { Card, CardContent } from "@/shared/ui/card";
import { Progress } from "@/shared/ui/progress";
import { Separator } from "@/shared/ui/separator";
import { Eyebrow } from "@/shared/ui/kit";

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="px-4 py-3">
      <Eyebrow className="mb-1.5">{label}</Eyebrow>
      <div className="font-mono text-[17px] leading-none md:text-[21px]">{value}</div>
    </div>
  );
}

// Кю и дан — независимые лестницы (см. backend, rankdomain): дан не отменяет
// кю, просто становится более престижной меткой личности, если уже
// получен. Полоса прогресса — только у кю-лестницы и только пока дана нет:
// у кю известна нижняя граница (0), поэтому её процент честный; для дана
// известен только next_threshold, без своего нижнего порога, поэтому у него
// — только числа в статах (рейтинг Эло), без выдуманного бара.
export function RankCard({
  rank,
  dan,
  duelRating,
  duelWins,
  duelLosses,
  dojoSolved,
  className,
}: {
  rank: Rank;
  dan?: Dan;
  duelRating: number;
  duelWins: number;
  duelLosses: number;
  dojoSolved: number;
  className?: string;
}) {
  const badgeValue = dan ? String(dan.dan) : String(rank.kyu);
  const badgeUnit = dan ? "ДАН" : "КЮ";
  // Полоса и "до следующего кю" — только у того, у кого кю-лестница ещё
  // впереди и дана нет: у обладателя дана карточка говорит про дан, а кю
  // остаётся короткой подписью (ревью волны 2, п. 4).
  const showKyuProgress = !dan && !!rank.next_threshold;
  const progressPct = showKyuProgress ? Math.min(100, Math.round((rank.points / rank.next_threshold!) * 100)) : null;

  return (
    <Card className={cn("border-t-2 border-t-brand", className)}>
      <CardContent className="flex flex-1 items-start gap-4 p-5">
        <div className="flex size-14 shrink-0 flex-col items-center justify-center gap-0.5 rounded border bg-muted">
          <span className="font-mono text-[21px] leading-none">{badgeValue}</span>
          <span className="font-mono text-[9.5px] tracking-[0.16em] text-state">{badgeUnit}</span>
        </div>
        <div className="min-w-0 flex-1">
          <div className="font-mono text-[17px] font-bold tracking-tight md:text-[21px]">{rank.points} очков додзё</div>
          {progressPct !== null ? (
            <>
              <Progress value={progressPct} className="mt-4 h-1.5" />
              <p className="mt-2 font-mono text-[12px] text-muted-foreground">
                до следующего кю — {rank.next_threshold! - rank.points} (порог {rank.next_threshold})
              </p>
            </>
          ) : (
            <p className="mt-1.5 font-mono text-[12px] text-muted-foreground">
              {dan ? `кю-лестница пройдена — ${rank.kyu} кю` : "вершина кю-лестницы"}
            </p>
          )}
        </div>
      </CardContent>
      <Separator />
      <div className="grid grid-cols-3 divide-x">
        <Stat label="рейтинг Эло" value={String(duelRating)} />
        <Stat label="дуэли" value={`${duelWins} — ${duelLosses}`} />
        <Stat label="задач сдано" value={String(dojoSolved)} />
      </div>
    </Card>
  );
}
