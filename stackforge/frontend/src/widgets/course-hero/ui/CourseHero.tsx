import Link from "next/link";
import { ArrowRight, Award, Code2, Terminal, Users } from "lucide-react";
import { CourseStateBadge, courseTypeLabel, formatPrice, type Course, type EnrollMode } from "@/entities/course";
import { CourseCover } from "@/entities/course/ui/CourseCover";
import type { LessonListItem } from "@/entities/lesson";
import { Button } from "@/shared/ui/button";
import { Card } from "@/shared/ui/card";
import { EnrollButton } from "@/features/manage-course";
import { BuyButton } from "@/features/buy-course";
import { Progress } from "@/shared/ui/progress";
import { Eyebrow } from "@/shared/ui/kit";
import { markdownExcerpt, plural } from "@/shared/lib";

function Fact({ value, unit }: { value: number; unit: [string, string, string] }) {
  return (
    <div className="flex items-baseline gap-2">
      <dt className="text-[22px] leading-none">{value}</dt>
      <dd className="text-muted-foreground">{plural(value, unit)}</dd>
    </div>
  );
}

function Stat({ label, done, total, unit }: { label: string; done: number; total: number; unit: [string, string, string] }) {
  return (
    <div className="px-5 py-3.5">
      <Eyebrow className="mb-1.5">{label}</Eyebrow>
      <span className="font-mono text-[16px]">
        {done}
        <span className="text-muted-foreground"> / {total}</span>
      </span>
      <span className="ml-2 text-[12.5px] text-muted-foreground">{plural(total, unit)}</span>
    </div>
  );
}

// Шапка курса студента: название и описание, личный прогресс и единственное
// действие экрана — «Продолжить» (ember). Прогресс и порядок «следующего
// урока» считает сервер (enrollment.progress, оглавление), здесь только
// показ. У преподавателя/админа прогресса нет — вместо него ссылка на ростер.
export function CourseHero({
  course,
  lessons,
  tasksTotal,
  tasksPassed,
  progress,
  nextLesson,
  staff,
  enrollMode,
  certificate = false,
  pendingCheckoutUrl,
}: {
  course: Course;
  lessons: LessonListItem[];
  tasksTotal: number;
  tasksPassed: number;
  // progress — процент из enrollment; нет у не записанного (преподаватель).
  progress?: number;
  nextLesson: LessonListItem | null;
  staff: boolean;
  // Что может сделать зритель, если он не записан: записаться, ждать выдачи
  // доступа, быть приглашённым. У записанного и у преподавателя не используется.
  enrollMode: EnrollMode;
  // certificate — платформенный курс пройден: есть сертификат.
  certificate?: boolean;
  // pendingCheckoutUrl — у покупателя есть неоплаченный заказ: ссылка «Продолжить оплату».
  pendingCheckoutUrl?: string;
}) {
  const sandbox = course.type === "ssh_sandbox";
  const TypeIcon = sandbox ? Terminal : Code2;
  const lessonsDone = lessons.filter((l) => l.has_tasks && l.tasks_passed >= l.tasks_total).length;
  const lessonsWithTasks = lessons.filter((l) => l.has_tasks).length;
  const completed = !nextLesson && tasksTotal > 0 && tasksPassed >= tasksTotal;
  const started = tasksPassed > 0;
  const firstLesson = [...lessons].sort((a, b) => a.position - b.position)[0] ?? null;
  const target = nextLesson ?? firstLesson;

  return (
    <Card className={sandbox ? "mb-8 overflow-hidden border-t-2 border-t-state" : "mb-8 overflow-hidden border-t-2 border-t-brand"}>
      <div className="grid lg:grid-cols-[minmax(0,1.5fr)_minmax(300px,0.5fr)]">
        <section className="flex flex-col p-6 sm:p-8">
          <div className="mb-5 flex flex-wrap items-center gap-3">
            <span
              className={
                sandbox
                  ? "flex size-10 items-center justify-center rounded border bg-state-soft text-state"
                  : "flex size-10 items-center justify-center rounded border bg-brand-soft text-brand"
              }
            >
              <TypeIcon className="size-5" strokeWidth={1.5} aria-hidden />
            </span>
            <Eyebrow tone={sandbox ? "state" : "brand"}>{courseTypeLabel[course.type]}</Eyebrow>
            {course.state !== "live" && <CourseStateBadge state={course.state} />}
            {course.audience === "platform" && (
              <span className="rounded border px-2 py-0.5 font-mono text-[11px] text-foreground">{formatPrice(course.price_rub)}</span>
            )}
          </div>
          <h1 className="max-w-3xl font-mono text-3xl font-bold leading-tight tracking-tight sm:text-4xl">{course.title}</h1>
          {course.description ? (
            <p className="mt-4 line-clamp-3 max-w-[70ch] text-muted-foreground">{markdownExcerpt(course.description)}</p>
          ) : (
            <p className="mt-4 text-sm text-muted-foreground">Описание курса пока готовится.</p>
          )}
          <dl className="mt-6 flex flex-wrap gap-x-8 gap-y-3 font-mono text-[13px]">
            <Fact value={lessons.length} unit={["урок", "урока", "уроков"]} />
            <Fact value={tasksTotal} unit={["задача", "задачи", "задач"]} />
            {lessons.length - lessonsWithTasks > 0 && <Fact value={lessons.length - lessonsWithTasks} unit={["теория", "теории", "теорий"]} />}
          </dl>
        </section>

        <aside className="flex flex-col border-t bg-muted/40 lg:border-l lg:border-t-0">
          <CourseCover sandbox={sandbox} className="h-28 shrink-0" />
          <div className="flex flex-1 flex-col justify-center gap-5 p-6 sm:p-8">
          {progress !== undefined ? (
            <div>
              <div className="flex items-baseline justify-between gap-3">
                <Eyebrow>твой прогресс</Eyebrow>
                <span className="font-mono text-[28px] leading-none">{progress}%</span>
              </div>
              <Progress value={progress} className="mt-3 h-2" />
              <p className="mt-2 text-[12.5px] text-muted-foreground">
                {completed ? "Курс пройден полностью" : `решено ${tasksPassed} из ${tasksTotal} задач`}
              </p>
            </div>
          ) : null}

          {certificate ? (
            <div className="flex flex-col gap-2">
              <Button className="h-11 gap-2" asChild>
                <Link href={`/courses/${course.id}/certificate`}>
                  <Award className="size-4" aria-hidden />
                  Сертификат
                </Link>
              </Button>
              <p className="text-[12.5px] text-muted-foreground">Курс пройден — сертификат можно распечатать или сохранить в PDF.</p>
            </div>
          ) : completed ? (
            <Button variant="outline" className="h-11 gap-2" asChild>
              <Link href="/missions">
                Открыть миссии
                <ArrowRight className="size-4" />
              </Link>
            </Button>
          ) : !staff && progress === undefined ? (
            // Не записан: вместо «Начать курс» (материалы закрыты) — способ попасть на курс.
            <div className="flex flex-col gap-2">
              {enrollMode === "open" ? (
                <EnrollButton courseId={course.id} />
              ) : enrollMode === "buy" ? (
                <>
                  <BuyButton title={course.title} slug={course.slug} courseId={course.id} label={`Купить за ${formatPrice(course.price_rub)}`} />
                  {pendingCheckoutUrl && (
                    <p className="text-[12.5px] text-muted-foreground">
                      Есть неоплаченный заказ.{" "}
                      <a href={pendingCheckoutUrl.includes("/pay/dev?") ? pendingCheckoutUrl + "&course=" + course.id : pendingCheckoutUrl} className="text-brand hover:underline">
                        Продолжить оплату
                      </a>
                    </p>
                  )}
                </>
              ) : (
                <p className="text-sm text-muted-foreground">
                  {enrollMode === "paid"
                    ? `Платный курс — ${formatPrice(course.price_rub)}. Доступ выдаёт администратор.`
                    : enrollMode === "closed"
                      ? "Курс закрыт для новых записей."
                      : "На этот курс записывает преподаватель — по приглашению."}
                </p>
              )}
            </div>
          ) : target && !staff ? (
            <div className="flex flex-col gap-2">
              <Button className="h-11 gap-2" asChild>
                <Link href={`/courses/${course.id}/lessons/${target.id}`}>
                  {started ? "Продолжить" : "Начать курс"}
                  <ArrowRight className="size-4" />
                </Link>
              </Button>
              <p className="truncate text-[12.5px] text-muted-foreground">{target.title}</p>
            </div>
          ) : null}

          {staff && (
            <Button variant="outline" asChild>
              <Link href={`/courses/${course.id}/roster`}>
                <Users /> Ростер курса
              </Link>
            </Button>
          )}
          </div>
        </aside>
      </div>
      <div className="grid grid-cols-2 divide-x border-t">
        <Stat label="уроки с задачами" done={lessonsDone} total={lessonsWithTasks} unit={["урок", "урока", "уроков"]} />
        <Stat label="задачи" done={tasksPassed} total={tasksTotal} unit={["задача", "задачи", "задач"]} />
      </div>
    </Card>
  );
}
