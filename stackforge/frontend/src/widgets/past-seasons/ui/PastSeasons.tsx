import { profileHref } from "@/entities/user/model/href";
import Link from "next/link";
import { Crown } from "lucide-react";
import { cn } from "cn";
import type { PastSeason } from "@/entities/season/model/types";
import { seasonMonth } from "@/entities/season/model/format";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";

// Золото первого места — тот же цвет медали, что у лестницы (Ladder, MEDAL[1]).
const GOLD = "text-[#C08A1E] dark:text-[#E3B341]";

/**
 * Прошлые сезоны: месяц, сёгун сезона и место
 * запросившего в его итогах ("—", если он в том месяце ничего не
 * заработал). Блок не рендерится, пока не закрылся ни один сезон.
 */
export function PastSeasons({ seasons }: { seasons: PastSeason[] }) {
  if (seasons.length === 0) return null;
  return (
    <Card>
      <CardHeader className="p-4 pb-2">
        <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Прошлые сезоны</CardTitle>
      </CardHeader>
      <CardContent className="p-4 pt-0">
        <div className="flex items-center gap-3 pb-1">
          <Eyebrow className="w-16 shrink-0">месяц</Eyebrow>
          <Eyebrow className="flex-1">сёгун сезона</Eyebrow>
          <Eyebrow className="w-12 shrink-0 text-right">место</Eyebrow>
        </div>
        {seasons.map((s) => (
          <div key={s.period} className="flex items-center gap-3 border-t py-2.5">
            <span className="w-16 shrink-0 font-mono text-[12px] text-muted-foreground">{seasonMonth(s.period)}</span>
            {s.winner ? (
              <span className="flex min-w-0 flex-1 items-center gap-1.5 font-mono text-[12.5px]">
                <Crown className={cn("size-3.5 shrink-0", GOLD)} strokeWidth={2.75} />
                <Link href={profileHref(s.winner.nickname)} className="truncate hover:text-brand hover:underline">
                  @{s.winner.nickname}
                </Link>
              </span>
            ) : (
              <span className="min-w-0 flex-1 truncate text-[12.5px] text-muted-foreground">никто не набрал очков</span>
            )}
            <span className={cn("w-12 shrink-0 text-right font-mono text-[13px]", !s.me && "text-muted-foreground")}>
              {s.me ? s.me.place : "—"}
            </span>
          </div>
        ))}
      </CardContent>
    </Card>
  );
}
