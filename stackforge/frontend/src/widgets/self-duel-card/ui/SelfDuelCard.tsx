"use client";

import { useState } from "react";
import Link from "next/link";
import { Dices, Play } from "lucide-react";
import { branchLabel, difficultyLabel, type Task } from "@/entities/task/model/types";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";

function tierLabel(t: Task): string | null {
  if (t.kyu_tier != null) return `${t.kyu_tier} кю`;
  if (t.dan_tier != null) return `${t.dan_tier} дан`;
  return null;
}

// Пул кандидатов — нерешённые миссии на ступень выше из самой слабой ветки
// (см. CLAUDE.md, Волна 2, Блок 6) — целиком считает сервер (GET
// /me/self-duel-pool): каталог приходит страницами, и выбирать из
// загруженной страницы значило бы выбирать не из всех. Здесь только бросок
// костей; пустой пул — карточки нет.
export function SelfDuelCard({ pool, className }: { pool: Task[]; className?: string }) {
  // Первая задача — без случайности: иначе сервер и гидратация выбрали бы
  // разные и разметка разошлась бы. Случайность — только по нажатию.
  const [pick, setPick] = useState<Task | null>(pool[0] ?? null);

  if (pool.length === 0) return null;

  function roll() {
    let next = pool[Math.floor(Math.random() * pool.length)];
    while (next.id === pick?.id) next = pool[Math.floor(Math.random() * pool.length)];
    setPick(next);
  }

  return (
    <Card className={className}>
      <CardContent className="relative flex flex-1 flex-col p-4">
        {pool.length > 1 && (
          <Button
            variant="ghost"
            size="icon"
            className="absolute right-2.5 top-2.5 size-8 text-muted-foreground hover:text-foreground"
            onClick={roll}
            aria-label="Выбрать другую задачу"
            title="Выбрать другую задачу"
          >
            <Dices className="size-4" />
          </Button>
        )}
        <Eyebrow tone="state" className="mb-3">
          задача на вырост
        </Eyebrow>
        {pick && (
          <>
            <Link href={`/missions/${pick.id}`} className="block text-[14px] hover:text-brand">
              {pick.title}
            </Link>
            <div className="mt-2 flex flex-wrap items-center gap-1.5">
              {tierLabel(pick) && (
                <Badge variant={pick.dan_tier != null ? "brand" : "outline"} className="text-[11px]">
                  {tierLabel(pick)}
                </Badge>
              )}
              <span className="font-mono text-[11.5px] text-muted-foreground">
                {branchLabel[pick.type]} · {difficultyLabel[pick.difficulty]}
              </span>
            </div>
          </>
        )}
        {pick && (
          <div className="mt-auto pt-4">
            <Button className="h-10 w-full gap-1.5" asChild>
              <Link href={`/missions/${pick.id}`}>
                <Play className="size-3.5" />
                Запустить задачу
              </Link>
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
