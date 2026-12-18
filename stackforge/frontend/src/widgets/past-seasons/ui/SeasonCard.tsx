import { profileHref } from "@/entities/user/model/href";
import Link from "next/link";
import type { CurrentSeason } from "@/entities/season/model/types";
import { seasonMonth } from "@/entities/season/model/format";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";

// Лестница текущего сезона — очки, заработанные в этом месяце (её верх —
// сёгун в шапке лидерборда, там же дни до сброса). Пока никто ничего не
// заработал, честный текст вместо пустой таблицы.
export function SeasonCard({ season }: { season: CurrentSeason }) {
  const meInTop = season.me ? season.top.some((s) => s.user_id === season.me!.user_id) : false;
  return (
    <Card>
      <CardHeader className="p-4 pb-2">
        <Eyebrow tone="state" className="mb-1.5">
          сезон · {seasonMonth(season.period)}
        </Eyebrow>
        <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Лестница сезона</CardTitle>
      </CardHeader>
      <CardContent className="p-4 pt-0">
        {season.top.length === 0 ? (
          <p className="text-[13px] leading-relaxed text-muted-foreground">В этом месяце пока никто не заработал очков — реши задачу и возглавь сезон.</p>
        ) : (
          <ul className="divide-y">
            {season.top.map((s) => (
              <Row key={s.user_id} place={s.place} nickname={s.nickname} points={s.points} me={s.user_id === season.me?.user_id} />
            ))}
            {season.me && !meInTop && <Row place={season.me.place} nickname={season.me.nickname} points={season.me.points} me />}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}

function Row({ place, nickname, points, me }: { place: number; nickname: string; points: number; me: boolean }) {
  return (
    <li className="flex items-center justify-between gap-2 py-2 font-mono text-[13px] first:pt-0 last:pb-0">
      <span className={me ? "font-bold text-brand" : ""}>
        <span className="mr-2 text-muted-foreground">{place}</span>
        <Link href={profileHref(nickname)} className="hover:text-brand hover:underline">
          @{nickname}
        </Link>
      </span>
      <span className="text-muted-foreground">{points}</span>
    </li>
  );
}
