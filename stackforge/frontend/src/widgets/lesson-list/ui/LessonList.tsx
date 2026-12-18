import Link from "next/link";
import { BookOpen, Check } from "lucide-react";
import { cn } from "cn";
import { ScheduleChip, type LessonListItem, type LessonModule } from "@/entities/lesson";
import { groupLessonsByModule } from "@/entities/lesson/model/sections";
import { EmptyState } from "@/shared/ui";
import { Progress } from "@/shared/ui/progress";

// Программа курса как путь: слева номер урока на вертикальной линии, справа
// статус по задачам. Статусы — по серверным счётчикам оглавления
// (tasks_passed/tasks_total): пройден, следующий (nextLessonId, его выбирает
// findNextLesson), не начат; урок-теория без задач статуса не имеет.
export function LessonList({
  courseId,
  lessons,
  modules = [],
  nextLessonId,
}: {
  courseId: string | number;
  lessons: LessonListItem[];
  modules?: LessonModule[];
  nextLessonId: number | null;
}) {
  if (lessons.length === 0) {
    return <EmptyState icon={BookOpen} title="Уроков пока нет" description="Они появятся здесь, как только преподаватель их добавит." />;
  }

  const sections = groupLessonsByModule(lessons, modules);

  return (
    <ol className="relative flex flex-col gap-1">
      <span className="absolute bottom-6 left-[27px] top-6 w-px bg-border" aria-hidden />
      {sections.flatMap((section) => [
        section.module && (
          <li key={`module-${section.module.id}-${section.lessons[0].id}`} className="relative z-10 mt-3 px-3 pb-1 first:mt-0">
            <h3 className="font-mono text-[12px] font-bold uppercase tracking-[0.1em] text-brand">{section.module.title}</h3>
          </li>
        ),
        ...section.lessons.map((l) => {
          const i = lessons.indexOf(l);
          const done = l.has_tasks && l.tasks_passed >= l.tasks_total;
          const next = l.id === nextLessonId;
          const pct = l.tasks_total > 0 ? Math.round((l.tasks_passed / l.tasks_total) * 100) : 0;
          return (
            <li key={l.id}>
              <Link
                href={`/courses/${courseId}/lessons/${l.id}`}
                aria-current={next ? "step" : undefined}
                className={cn(
                  "relative flex items-center gap-4 rounded border border-transparent p-3 transition-colors hover:bg-accent",
                  next && "border-state/40 bg-state-soft hover:bg-state-soft",
                )}
              >
                <span
                  className={cn(
                    "relative z-10 flex size-8 shrink-0 items-center justify-center rounded border bg-card font-mono text-[13px]",
                    done && "border-success/50 text-success",
                    next && "border-state text-state",
                    !done && !next && "text-muted-foreground",
                  )}
                >
                  {done ? <Check className="size-4" aria-hidden /> : !l.has_tasks ? <BookOpen className="size-3.5" aria-hidden /> : i + 1}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate">{l.title}</span>
                  <span className={cn("mt-0.5 block font-mono text-[11.5px]", next ? "text-state" : "text-muted-foreground")}>
                    {l.state === "draft" ? "черновик · виден только админу · " : ""}
                    {next ? "следующий урок" : done ? "пройден" : l.has_tasks ? "не начат" : "теория"}
                    {!done && l.has_tasks && l.tasks_passed > 0 && !next && " · в процессе"}
                    {l.schedule && l.schedule.state !== "done" && " · "}
                    <ScheduleChip schedule={l.schedule} className="text-[11.5px]" />
                  </span>
                </span>
                {l.has_tasks && (
                  <span className="hidden shrink-0 items-center gap-3 sm:flex">
                    <Progress value={pct} className="h-1.5 w-24" />
                    <span className="w-10 text-right font-mono text-[12px] text-muted-foreground">
                      {l.tasks_passed}/{l.tasks_total}
                    </span>
                  </span>
                )}
              </Link>
            </li>
          );
        }),
      ])}
    </ol>
  );
}
