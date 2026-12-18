"use client";

import { useCallback } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Crown } from "lucide-react";
import { cn } from "cn";
import type { DojoLeaderboard, DuelsLeaderboard, LeaderboardScope } from "@/entities/leaderboard";
import type { CurrentSeason, PastSeason } from "@/entities/season";
import type { Task } from "@/entities/task/model/types";
import { profileHref } from "@/entities/user/model/href";
import { seasonMonth } from "@/entities/season/model/format";
import { PastSeasons } from "@/widgets/past-seasons";
import { SeasonCard } from "@/widgets/past-seasons/ui/SeasonCard";
import { Ladder, duelsToRow, dojoToRow } from "@/widgets/leaderboard-ladder";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { Progress } from "@/shared/ui/progress";
import { Separator } from "@/shared/ui/separator";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";

// percentile — арифметика над реальными place/total, ничего не выдумываем:
// "выше N% додзё" = доля тех, кто позади тебя.
function percentile(place: number, total: number): number {
  if (total <= 1) return 100;
  return Math.round(((total - place) / total) * 100);
}

// weekMovement — подпись недельного движения своей строки: сдвиг приходит
// с сервера готовым, здесь только слова. Нет сдвига (не было в снимке
// понедельника) — подписи нет.
function weekMovement(movement: number | undefined): string | null {
  if (movement === undefined) return null;
  if (movement === 0) return "без движения за неделю";
  const n = Math.abs(movement);
  return `${movement > 0 ? "+" : "−"}${n} ${plural(n, ["позиция", "позиции", "позиций"])} за неделю`;
}

// Ссылки переключателей держат все текущие параметры адреса (scope, limit,
// tab), а не только свой — иначе смена одного фильтра сбрасывала бы другой.
function leaderboardHref(tab: "pvp" | "pve", overrides: { scope?: LeaderboardScope; limit?: number }): string {
  const params = new URLSearchParams();
  const scope = overrides.scope;
  if (scope === "group") params.set("scope", "group");
  if (overrides.limit !== undefined) params.set("limit", String(overrides.limit));
  if (tab === "pve") params.set("tab", "pve");
  const qs = params.toString();
  return qs ? `?${qs}` : "?";
}

function ScopeToggle({ scope, tab, limit }: { scope: LeaderboardScope; tab: "pvp" | "pve"; limit: number }) {
  const option = (value: LeaderboardScope, label: string) => (
    <Link
      href={leaderboardHref(tab, { scope: value, limit })}
      className={cn(
        "rounded-[3px] px-3 py-1.5 font-mono text-[12.5px] transition-colors",
        scope === value ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
      )}
    >
      {label}
    </Link>
  );
  return (
    <div className="inline-flex shrink-0 rounded-md bg-muted p-[3px]">
      {option("all", "все")}
      {option("group", "моя группа")}
    </div>
  );
}

function ShowMore({
  shown,
  total,
  scope,
  limit,
  tab,
}: {
  shown: number;
  total: number;
  scope: LeaderboardScope;
  limit: number;
  tab: "pvp" | "pve";
}) {
  if (shown >= total) return null;
  return (
    <div className="border-t px-5 py-3 text-center">
      <Link href={leaderboardHref(tab, { scope, limit: limit + 50 })} className="font-mono text-[12.5px] text-brand hover:opacity-80">
        показать ещё →
      </Link>
    </div>
  );
}

/**
 * Витрина, действий на ней нет — ember на этом экране не появляется вовсе
 * (см. CLAUDE.md, "Шаг 5"). Сезон — календарный месяц; сёгун — верх
 * лестницы сезона (очки, заработанные в месяце), серия его дней считается
 * на сервере (Волна 2, Блок 10). Колонка "неделя" — у обеих лестниц, от
 * снимка мест на понедельник.
 */
export function LeaderboardBoard({
  duels,
  dojo,
  scope,
  limit,
  season,
  pastSeasons,
  challengeTasks,
}: {
  duels: DuelsLeaderboard;
  dojo: DojoLeaderboard;
  scope: LeaderboardScope;
  limit: number;
  season: CurrentSeason;
  pastSeasons: PastSeason[];
  // challengeTasks — задачи для «Вызвать» в строках обеих лестниц.
  challengeTasks: Task[];
}) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const rawTab = searchParams.get("tab");
  const tab: "pvp" | "pve" = rawTab === "pve" ? "pve" : "pvp";

  // Вкладка — в адресе (?tab=), не в локальном состоянии: иначе выбор
  // слетает при обновлении страницы.
  const setTab = useCallback(
    (next: "pvp" | "pve") => {
      const params = new URLSearchParams(searchParams);
      if (next === "pvp") {
        params.delete("tab");
      } else {
        params.set("tab", next);
      }
      const qs = params.toString();
      router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
    },
    [pathname, router, searchParams],
  );

  const duelsRows = duels.items.map(duelsToRow);
  const dojoRows = dojo.items.map(dojoToRow);
  const duelsMe = duels.me ? duelsToRow(duels.me) : null;
  const dojoMe = dojo.me ? dojoToRow(dojo.me) : null;

  const activeTotal = tab === "pvp" ? duels.total : dojo.total;
  const activeRows = tab === "pvp" ? duelsRows : dojoRows;
  const activeMe = tab === "pvp" ? duelsMe : dojoMe;
  const activeMetricLabel = tab === "pvp" ? "Эло" : "очки";

  return (
    // На xl высоту ряда задаёт правая колонка карточек, левая (шапка + таблица)
    // растягивается ровно до её низа: колонка — relative, содержимое —
    // absolute inset-0, таблица прокручивается внутри. Так низ таблицы и
    // низ правых карточек на одной линии, а под ними — общий нижний отступ
    // страницы. min-h — чтобы при короткой правой колонке таблица не сжалась;
    // shrink-0 — иначе с явным min-h ряд сжимается до высоты окна, и правая
    // колонка вылезает за него, съедая нижний отступ.
    <div className="flex shrink-0 flex-col gap-4 xl:min-h-[640px] xl:flex-row">
      <div className="relative min-w-0 flex-1">
      <div className="flex min-w-0 flex-col gap-4 xl:absolute xl:inset-0">
        <Card>
          <CardContent className="flex items-center gap-5 p-5">
            <div className="flex size-14 shrink-0 items-center justify-center rounded border bg-muted">
              <Crown className="size-6 text-brand" />
            </div>
            <div className="min-w-0 flex-1">
              <Eyebrow tone="state">сёгун додзё · {seasonMonth(season.period)}</Eyebrow>
              {season.title ? (
                <div className="mt-2 truncate font-mono text-[21px] font-bold tracking-tight">
                  <Link href={profileHref(season.title.holder.nickname)} className="hover:text-brand">
                    @{season.title.holder.nickname}
                  </Link>{" "}
                  держит титул {season.title.held_days}{" "}
                  {plural(season.title.held_days, ["день", "дня", "дней"])}
                </div>
              ) : (
                <div className="mt-2 font-mono text-[16px] font-bold tracking-tight">Титул этого месяца пока ничей</div>
              )}
              <p className="mt-1.5 font-mono text-[12px] text-muted-foreground">
                титул переигрывается каждый месяц — {season.days_left} {plural(season.days_left, ["день", "дня", "дней"])} до сброса
              </p>
            </div>
            {/* «До 3 места» — сколько не хватает смотрящему до призового
                места. Уже в тройке или вне лестницы — блока нет. */}
            {activeRows[2] && activeMe && activeMe.place > 3 && (
              <>
                <Separator orientation="vertical" className="h-12" />
                <div className="shrink-0 text-right">
                  <Eyebrow className="mb-1.5">до 3 места</Eyebrow>
                  <div className="font-mono text-[21px] leading-none">
                    {Math.max(0, Number(activeRows[2].metric) - Number(activeMe.metric))} {activeMetricLabel}
                  </div>
                </div>
              </>
            )}
          </CardContent>
        </Card>

        <Tabs value={tab} onValueChange={(v) => setTab(v as "pvp" | "pve")} className="flex flex-col xl:min-h-0 xl:flex-1">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <TabsList className="w-fit">
              <TabsTrigger value="pvp" className="text-[13px]">
                Рейтинг Эло · дуэли
              </TabsTrigger>
              <TabsTrigger value="pve" className="text-[13px]">
                Очки додзё · практика
              </TabsTrigger>
            </TabsList>
            <ScopeToggle scope={scope} tab={tab} limit={limit} />
          </div>

          <TabsContent value="pvp" className="mt-3 xl:min-h-0 xl:flex-1">
            <Card className="flex h-full min-h-[420px] flex-col">
              <CardContent className="flex min-h-0 flex-1 flex-col p-0">
                <Ladder
                  rows={duelsRows}
                  total={duels.total}
                  meRow={duelsMe}
                  metricLabel="Эло"
                  extraLabel="победы"
                  notRankedCaption="Сыграй рейтинговую дуэль, чтобы попасть в таблицу."
                  challengeTasks={challengeTasks}
                />
                <ShowMore shown={duelsRows.length} total={duels.total} scope={scope} limit={limit} tab={tab} />
              </CardContent>
            </Card>
          </TabsContent>

          <TabsContent value="pve" className="mt-3 xl:min-h-0 xl:flex-1">
            <Card className="flex h-full min-h-[420px] flex-col">
              <CardContent className="flex min-h-0 flex-1 flex-col p-0">
                <Ladder
                  rows={dojoRows}
                  total={dojo.total}
                  meRow={dojoMe}
                  metricLabel="очки"
                  extraLabel="задач"
                  notRankedCaption="Реши хотя бы одну задачу, чтобы попасть в таблицу."
                  challengeTasks={challengeTasks}
                />
                <ShowMore shown={dojoRows.length} total={dojo.total} scope={scope} limit={limit} tab={tab} />
              </CardContent>
            </Card>
          </TabsContent>
        </Tabs>
      </div>
      </div>

      <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[330px]">
        <Card>
          <CardContent className="p-4">
            <Eyebrow tone="brand" className="mb-3">
              твоё место
            </Eyebrow>
            {activeMe ? (
              <>
                <div className="flex items-baseline gap-2">
                  <span className="font-mono text-[34px] leading-none">{activeMe.place}</span>
                  <span className="font-mono text-[12px] text-muted-foreground">из {activeTotal}</span>
                </div>
                <Progress value={percentile(activeMe.place, activeTotal)} className="mt-4 h-1.5" />
                <p className="mt-2 font-mono text-[11.5px] text-muted-foreground">
                  выше {percentile(activeMe.place, activeTotal)}% додзё
                  {weekMovement(activeMe.movement) && <> · {weekMovement(activeMe.movement)}</>}
                </p>
              </>
            ) : (
              <p className="text-[13px] leading-relaxed text-muted-foreground">
                {tab === "pvp" ? "Сыграй рейтинговую дуэль, чтобы попасть в рейтинг." : "Реши хотя бы одну задачу, чтобы попасть в рейтинг."}
              </p>
            )}
            {season.best && (
              <>
                <Separator className="my-3.5" />
                <div className="flex justify-between font-mono text-[12px]">
                  <span className="text-muted-foreground">лучший результат</span>
                  <span>
                    {season.best.place} место · {seasonMonth(season.best.period)}
                  </span>
                </div>
              </>
            )}
          </CardContent>
        </Card>

        <SeasonCard season={season} />

        <Card>
          <CardHeader className="p-4 pb-2">
            <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Как считается</CardTitle>
          </CardHeader>
          <CardContent className="space-y-2.5 p-4 pt-0 text-[13.5px] leading-relaxed text-muted-foreground">
            <p>
              <span className="text-foreground">Эло</span> двигают только рейтинговые дуэли. Ставка зависит от разрыва: победа над
              сильнее себя даёт больше.
            </p>
            <p>
              <span className="text-foreground">Очки додзё</span> копятся за решённые задачи с весом по сложности — отдельная
              лестница, чтобы практика не проигрывала поединкам. <span className="text-foreground">Сезон</span> считает только очки,
              заработанные в этом месяце: карьерная сумма и ранг остаются как есть.
            </p>
          </CardContent>
        </Card>

        <PastSeasons seasons={pastSeasons} />
      </div>
    </div>
  );
}
