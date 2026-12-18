"use client";

import { useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { ArrowRight } from "lucide-react";
import { cn } from "cn";
import { Button } from "@/shared/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";

export type LessonStep = "theory" | "task";

function parseStep(raw: string | null): LessonStep | null {
  return raw === "theory" || raw === "task" ? raw : null;
}

/**
 * Урок шагами «1 Теория → 2 Задача» (см. CLAUDE.md, «Каркас»): сверху полоса
 * урока — слева триггер оглавления (слот `toc`), справа переключатель шагов;
 * ниже — ровно один шаг на всю ширину панели. Одинаково на всех ширинах.
 * На шаге «Задача» справа от шагов — ссылка на следующий урок (если он есть).
 *
 * Текущий шаг живёт в URL (`?step=theory|task`), чтобы перезагрузка и «назад»
 * возвращали туда же. Стартовый шаг решает сервер (`initialStep`, см.
 * LessonDetailView) — он же и запасной, пока параметра в URL нет. Смена шага —
 * `window.history.replaceState`, а не `router.replace`: нативный History API
 * синхронизируется с useSearchParams без запроса на сервер, а навигация
 * роутера на другой searchParams перерендерила бы страницу заново (новый
 * сегмент → loading.tsx, размонтирование редактора и потеря набранного кода).
 *
 * Radix Tabs с `forceMount` + видимость через className (не атрибут `hidden`:
 * у Tailwind v4 он `!important` в `@layer base`, утилиты его не перебивают).
 * Шаг «Задача» монтируется только при первом реальном показе (`taskVisited`):
 * Monaco и xterm меряют контейнер в момент монтирования, а терминал ещё и
 * поднимает песочницу — незачем делать это студенту, который читает теорию.
 * После первого показа шаг не размонтируется: код в редакторе и сессия
 * терминала переживают переключение на теорию и обратно.
 */
export function LessonBody({
  initialStep,
  toc,
  theory,
  taskPanel,
  nextLessonHref,
}: {
  initialStep: LessonStep;
  // Триггер оглавления курса — слот, а не импорт: соседний виджет (FSD).
  toc: React.ReactNode;
  theory: React.ReactNode;
  taskPanel: React.ReactNode | null;
  // Следующий урок курса; null у последнего урока. На «Теории» урока без
  // задачи — ember в конце колонки, на «Задаче» — ссылка в полосе урока
  // (ember там — «Отправить» рабочего места).
  nextLessonHref: string | null;
}) {
  const searchParams = useSearchParams();
  const hasTask = taskPanel !== null;
  const step: LessonStep = hasTask ? (parseStep(searchParams.get("step")) ?? initialStep) : "theory";

  // Производное «уже показывали» — setState прямо в рендере (штатный приём
  // React для состояния, выводимого из пропсов), без лишнего эффекта.
  const [taskVisited, setTaskVisited] = useState(step === "task");
  if (step === "task" && !taskVisited) setTaskVisited(true);

  function goTo(next: string) {
    const target = parseStep(next);
    if (!target || target === step) return;
    const params = new URLSearchParams(searchParams.toString());
    params.set("step", target);
    window.history.replaceState(null, "", `?${params.toString()}`);
  }

  return (
    <Tabs value={step} onValueChange={goTo} className="min-h-0 min-w-0 flex-1 gap-0">
      <div className="flex h-12 shrink-0 items-center justify-between gap-3 border-b bg-card px-2 md:px-4">
        {toc}
        {hasTask && (
          <div className="flex shrink-0 items-center gap-1 md:gap-2">
            <TabsList aria-label="Шаги урока" className="shrink-0">
              <TabsTrigger value="theory" className="gap-1.5 px-3 font-mono text-[12.5px]">
                <span className="text-muted-foreground">1</span> Теория
              </TabsTrigger>
              <TabsTrigger value="task" className="gap-1.5 px-3 font-mono text-[12.5px]">
                <span className="text-muted-foreground">2</span> Задача
              </TabsTrigger>
            </TabsList>
            {step === "task" && nextLessonHref && (
              <Button asChild variant="ghost" size="sm" className="gap-1.5 px-2 font-mono text-[12.5px] font-normal text-brand">
                <Link href={nextLessonHref} aria-label="Следующий урок" title="Следующий урок">
                  {/* Ниже sm в полосе ещё оглавление и шаги — только стрелка. */}
                  <span className="hidden sm:inline">Следующий урок</span>
                  <ArrowRight className="size-3.5" />
                </Link>
              </Button>
            )}
          </div>
        )}
      </div>

      {/* min-w-0 — иначе широкий блок кода в теории распирает строку и
          вытесняет панели за правый край экрана. */}
      <TabsContent
        value="theory"
        forceMount
        className={cn("min-h-0 min-w-0 overflow-y-auto", step === "theory" ? "block" : "hidden")}
      >
        <div className="mx-auto w-full min-w-0 max-w-[70ch] px-5 pb-10 pt-7 md:px-7">
          {theory}
          {hasTask ? (
            <div className="mt-10 flex justify-end border-t pt-6">
              <Button className="h-11 gap-2" onClick={() => goTo("task")}>
                К задаче <ArrowRight className="size-4" />
              </Button>
            </div>
          ) : (
            nextLessonHref && (
              <div className="mt-10 flex justify-end border-t pt-6">
                <Button asChild className="h-11 gap-2">
                  <Link href={nextLessonHref}>
                    Следующий урок <ArrowRight className="size-4" />
                  </Link>
                </Button>
              </div>
            )
          )}
        </div>
      </TabsContent>

      {hasTask && (
        <TabsContent
          value="task"
          forceMount={taskVisited || undefined}
          className={cn("min-h-0 min-w-0", step === "task" ? "flex" : "hidden")}
        >
          {taskPanel}
        </TabsContent>
      )}
    </Tabs>
  );
}
