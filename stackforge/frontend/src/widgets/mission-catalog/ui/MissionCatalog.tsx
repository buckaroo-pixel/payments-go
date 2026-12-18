"use client";

import { useOptimistic, useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Check, Compass, SearchX } from "lucide-react";
import { toast } from "sonner";
import type { BranchProgress } from "@/entities/branch-progress";
import type { Me } from "@/entities/user";
// Прямой импорт из model/, не из барреля @/entities/task — тот заодно
// реэкспортирует server-only API (entities/task/api/task-api.ts), и клиентский
// компонент, тянущий из барреля хоть одно РЕАЛЬНОЕ (не type-only) значение,
// тянет с собой и его — Next.js падает на "server-only в клиентском модуле".
import {
  branchLabel,
  type CatalogFilter,
  type CatalogSort,
  type CatalogTag,
  type MissionsPage,
  type Task,
} from "@/entities/task/model/types";
import { activeFilterCount, catalogHref, describeFilter } from "@/entities/task/model/catalog";
import { TaskTierBadge } from "@/entities/task/ui/TaskTierBadge";
import { loadMoreMissions } from "@/features/browse-missions";
import { cn } from "cn";
import { plural } from "@/shared/lib";
import { PracticeStrip } from "@/widgets/practice-strip";
import { SelfDuelCard } from "@/widgets/self-duel-card";
import { EmptyState } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";
import { Progress } from "@/shared/ui/progress";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { MissionFilters } from "./MissionFilters";

const TASK_FORMS: [string, string, string] = ["задача", "задачи", "задач"];

export function MissionCatalog({
  page,
  tags,
  filter,
  sort,
  branchProgress,
  me,
  practiceDays,
  selfDuelPool,
  isStudent,
}: {
  page: MissionsPage;
  tags: CatalogTag[];
  filter: CatalogFilter;
  sort: CatalogSort;
  branchProgress: BranchProgress[];
  me: Me;
  practiceDays: boolean[];
  selfDuelPool: Task[];
  isStudent: boolean;
}) {
  const router = useRouter();
  // Смена фильтра или порядка — переход по адресу в transition: старая
  // страница остаётся на экране (приглушённой), пока сервер не отдаст
  // новую; выбранные фильтры и порядок переключаются сразу.
  const [navigating, startNavigation] = useTransition();
  const [shown, setShown] = useOptimistic({ filter, sort });

  function navigate(nextFilter: CatalogFilter, nextSort: CatalogSort) {
    startNavigation(() => {
      setShown({ filter: nextFilter, sort: nextSort });
      router.push(catalogHref(nextFilter, nextSort), { scroll: false });
    });
  }

  const userKyu = me.rank.kyu;
  const userDan = me.dan?.dan;
  const filtered = activeFilterCount(filter) > 0;

  // Каталог пуст целиком — не фильтр виноват, показывать нечего.
  if (!filtered && page.total_count === 0) {
    return <EmptyState icon={Compass} title="Задач пока нет" description="Загляните позже — каталог миссий ещё пустой." />;
  }

  return (
    // Фильтры — над обеими колонками: так таблица задач и карточки справа
    // начинаются на одной высоте.
    <div className="flex flex-col gap-3">
      <MissionFilters
        filter={shown.filter}
        tags={tags}
        onChange={(next) => navigate(next, shown.sort)}
        sort={shown.sort}
        onSortChange={(next) => navigate(shown.filter, next)}
      />
      <div className="flex flex-col gap-4 xl:flex-row">
        <div className="flex min-w-0 flex-1 flex-col gap-3">
          <Card>
            <div className="flex items-center justify-between gap-3 px-4 py-3">
              <span className="block font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
                {page.total_count} {plural(page.total_count, TASK_FORMS)}
              </span>
            </div>
            <CardContent className={cn("p-0 transition-opacity", navigating && "opacity-60")} aria-busy={navigating}>
              {page.total_count === 0 ? (
                <EmptyState
                  icon={SearchX}
                  {...emptyFilterCopy(filter)}
                  action={
                    <Button variant="outline" size="sm" disabled={navigating} onClick={() => navigate({}, shown.sort)}>
                      Сбросить фильтры
                    </Button>
                  }
                  className="border-0"
                />
              ) : (
                // Новая первая страница (другой фильтр или порядок) —
                // новый список: дозагруженное к старой не приклеивается.
                <MissionRows key={catalogHref(filter, sort)} page={page} filter={filter} sort={sort} />
              )}
            </CardContent>
          </Card>
        </div>

        <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[312px]">
          {isStudent && <SelfDuelCard pool={selfDuelPool} />}
          <Card>
            <CardHeader className="space-y-1 p-4 pb-3">
              <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Ветки</CardTitle>
              <CardDescription className="text-[12.5px] leading-snug">Решено из доступного тебе сейчас</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3.5 p-4 pt-0">
              {branchProgress.filter((b) => b.available > 0).length === 0 && (
                <p className="text-[13px] leading-relaxed text-muted-foreground">Задач твоего уровня в ветках пока нет.</p>
              )}
              {branchProgress
                .filter((b) => b.available > 0)
                .map((b) => (
                  <div key={b.branch}>
                    <div className="mb-2 flex items-baseline justify-between gap-2 text-[13.5px]">
                      <span>{branchLabel[b.branch]}</span>
                      <span className="shrink-0 font-mono text-muted-foreground">
                        {b.solved} из {b.available} · <span className="text-foreground">{b.progress_pct}%</span>
                      </span>
                    </div>
                    <Progress value={b.progress_pct} className="h-1.5" />
                  </div>
                ))}
              {userKyu === 1 && userDan != null && (
                <p className="border-t pt-3 font-mono text-[11.5px] leading-relaxed text-muted-foreground">
                  Мастерская ступень открыта: в счёт идут дановские задачи
                </p>
              )}
            </CardContent>
          </Card>

          <PracticeStrip days={practiceDays} />
        </div>
      </div>
    </div>
  );
}

// Пустая выдача под фильтром — своя формулировка: только поиск, только
// состояние или сочетание (тогда перечисляем, что выбрано).
function emptyFilterCopy(filter: CatalogFilter): { title: string; description: string } {
  const only = (key: keyof CatalogFilter) =>
    Object.entries(filter).every(([k, v]) => k === key || v === undefined || (Array.isArray(v) && v.length === 0));
  if (filter.q && only("q")) {
    return {
      title: `По запросу «${filter.q}» задач нет`,
      description: "Проверьте написание или поищите по части названия или тега.",
    };
  }
  if (filter.status === "solved" && only("status")) {
    return { title: "Решённых задач пока нет", description: "Решите первую — она появится здесь." };
  }
  if (filter.status === "attempted" && only("status")) {
    return { title: "Начатых задач нет", description: "Всё, за что вы брались, уже решено — или вы ещё не начинали." };
  }
  return {
    title: "Под эти фильтры задач нет",
    description: `Выбрано: ${describeFilter(filter)}. Ослабьте фильтры или сбросьте их.`,
  };
}

// MissionRows — строки каталога в порядке сервера и «Показать ещё»:
// следующая страница того же фильтра и порядка дописывается в конец.
// Каталог пагинируется смещением, поэтому задача, заведённая между
// запросами, может сдвинуть выдачу на строку — повтор отбрасываем по id.
function MissionRows({ page, filter, sort }: { page: MissionsPage; filter: CatalogFilter; sort: CatalogSort }) {
  const [items, setItems] = useState<Task[]>(page.items);
  const [cursor, setCursor] = useState<string | undefined>(page.next_cursor);
  const [loading, startLoading] = useTransition();

  function loadMore() {
    if (!cursor) return;
    startLoading(async () => {
      try {
        const next = await loadMoreMissions({ ...filter, sort, cursor });
        setItems((prev) => {
          const seen = new Set(prev.map((t) => t.id));
          return [...prev, ...next.items.filter((t) => !seen.has(t.id))];
        });
        setCursor(next.next_cursor);
      } catch {
        toast.error("Не удалось загрузить ещё задачи — попробуйте ещё раз");
      }
    });
  }

  return (
    <>
      <Table>
        <TableHeader className="sr-only">
          <TableRow>
            <TableHead>Статус</TableHead>
            <TableHead>Тир</TableHead>
            <TableHead>Задача</TableHead>
            <TableHead>Ветка</TableHead>
            <TableHead>Решили</TableHead>
            <TableHead>Сдачи</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {items.map((t) => (
            <TableRow key={t.id}>
              <TableCell className="w-8 pl-4">
                {t.state === "solved" ? (
                  <Check className="size-3.5 text-success" aria-label="решено" />
                ) : t.state === "attempted" ? (
                  <span className="block size-1.5 bg-state" aria-label="есть попытки" role="img" />
                ) : (
                  <span className="block size-1.5 bg-muted-foreground/30" aria-label="ещё не пробовали" role="img" />
                )}
              </TableCell>
              <TableCell className="w-16">
                <TaskTierBadge task={t} />
              </TableCell>
              <TableCell>
                <Link href={`/missions/${t.id}`} className="text-[14px] hover:text-brand">
                  {t.title}
                </Link>
                {t.tags && t.tags.length > 0 && (
                  <div className="mt-1 flex flex-wrap gap-2 font-mono text-[11.5px] text-muted-foreground">
                    {t.tags.map((g) => (
                      <span key={g}>#{g}</span>
                    ))}
                  </div>
                )}
              </TableCell>
              <TableCell className="hidden w-40 font-mono text-[11.5px] text-muted-foreground lg:table-cell">
                {branchLabel[t.type]}
              </TableCell>
              <TableCell className="hidden w-24 text-right font-mono text-[12px] text-muted-foreground md:table-cell">
                решили {t.solved_count ?? 0}
              </TableCell>
              <TableCell className="w-14 pr-4 text-right font-mono text-[12px]">{t.success_rate_pct ?? 0}%</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {cursor && (
        <div className="flex items-center justify-between gap-3 border-t px-4 py-2">
          <span className="font-mono text-[11.5px] text-muted-foreground">
            показано {items.length} из {page.total_count}
          </span>
          <Button variant="link" size="sm" className="h-8 px-0" disabled={loading} onClick={loadMore}>
            {loading ? "Загружаем…" : "Показать ещё →"}
          </Button>
        </div>
      )}
    </>
  );
}
