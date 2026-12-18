import Link from "next/link";
import { Check } from "lucide-react";
import type { LessonsByCourse } from "@/entities/lesson";
import { ScheduleChip } from "@/entities/lesson/ui/ScheduleChip";
import { groupLessonsByModule } from "@/entities/lesson/model/sections";
import { cn } from "cn";
import { Progress } from "@/shared/ui/progress";

/**
 * Оглавление курса: список уроков со статусом по задачам (не по фактам
 * просмотра теории — того сервер не знает, см. CLAUDE.md, "Шаг 3"). Без
 * "пройдено N из M уроков" — этого числа не существует, урок-теория без
 * задачи статуса не имеет; прогресс подписан по задачам курса целиком.
 * Чистый presentational-компонент — активный урок приходит пропом, не из
 * usePathname; рендерится внутри LessonTocSheet.
 */
export function LessonToc({
  courseId,
  courseTitle,
  activeLessonId,
  lessonsByCourse,
  onNavigate,
  className,
}: {
  courseId: string | number;
  courseTitle: string;
  activeLessonId: number;
  lessonsByCourse: LessonsByCourse;
  onNavigate?: () => void;
  className?: string;
}) {
  const { course_tasks_total, course_tasks_passed, lessons, modules } = lessonsByCourse;
  const sections = groupLessonsByModule(lessons, modules);
  const pct = course_tasks_total > 0 ? Math.round((course_tasks_passed / course_tasks_total) * 100) : 0;

  return (
    <div className={cn("flex flex-col gap-px", className)}>
      <div className="px-2 pb-3.5">
        <span className="block font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-brand">курс</span>
        <div className="mt-2 truncate font-mono text-[16px] font-bold tracking-tight">{courseTitle}</div>
        {course_tasks_total > 0 && (
          <>
            <Progress value={pct} className="mt-3 h-1" />
            <p className="mt-2 font-mono text-[11px] text-muted-foreground">
              сдано {course_tasks_passed} из {course_tasks_total} задач · {pct}%
            </p>
          </>
        )}
      </div>
      <div className="flex-1 overflow-y-auto">
        {sections.map((section) => (
          <div key={`${section.module?.id ?? "none"}-${section.lessons[0].id}`} className="flex flex-col gap-px">
            {section.module && (
              <h3 className="px-2.5 pb-1 pt-3 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-brand/70">{section.module.title}</h3>
            )}
            {section.lessons.map((l) => {
              const active = l.id === activeLessonId;
              const done = l.has_tasks && l.tasks_passed === l.tasks_total;
              const started = l.has_tasks && l.tasks_passed > 0 && !done;
              return (
                <Link
                  key={l.id}
                  href={`/courses/${courseId}/lessons/${l.id}`}
                  onClick={onNavigate}
                  aria-current={active ? "page" : undefined}
                  className={cn(
                    "flex h-11 items-center gap-2.5 rounded-md px-2.5 text-[13.5px] font-normal",
                    active ? "bg-brand-soft text-brand" : "text-muted-foreground hover:bg-muted hover:text-foreground",
                  )}
                >
                  {done ? (
                    <Check className="size-3.5 shrink-0 text-success" aria-label="пройден" />
                  ) : started ? (
                    <span className="size-2 shrink-0 rounded-full bg-state" aria-label="начат" role="img" />
                  ) : (
                    <span className="size-2 shrink-0 rounded-full border" aria-hidden="true" />
                  )}
                  <span className="shrink-0 font-mono text-[11px] text-muted-foreground">{l.position}</span>
                  <span className="truncate">{l.title}</span>
                  <span className="ml-auto flex shrink-0 items-center gap-2">
                    <ScheduleChip schedule={l.schedule} className="text-[10.5px]" />
                    {started && (
                      <span className="font-mono text-[10.5px] text-muted-foreground">
                        {l.tasks_passed}/{l.tasks_total}
                      </span>
                    )}
                  </span>
                </Link>
              );
            })}
          </div>
        ))}
      </div>
    </div>
  );
}
