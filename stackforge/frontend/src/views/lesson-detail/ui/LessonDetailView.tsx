import { notFound } from "next/navigation";
import { requireSession, isStaff } from "@/shared/session";
import { getLesson, listLessonsByCourse } from "@/entities/lesson";
import { getCourse } from "@/entities/course";
import { getTask } from "@/entities/task";
import type { Task } from "@/entities/task";
import { Markdown } from "@/shared/ui";
import { CoreApiError } from "@/shared/api";
import { Eyebrow } from "@/shared/ui/kit";
import { LessonTocSheet } from "@/widgets/lesson-toc";
import { LessonScheduleBanner } from "@/widgets/lesson-schedule-banner";
import { LessonBody, type LessonStep } from "@/widgets/lesson-body";
import { TaskWorkspace, loadTaskWorkspace } from "@/widgets/task-workspace";
import { LessonPrereqBanner, skippedPrereqs } from "@/widgets/lesson-prereq-banner";
import { PageTitle } from "@/widgets/app-shell";

// readingMinutes — арифметика над реальным текстом урока (слова / 200 в
// минуту), не выдуманное число: тот же принцип, что и "решено N из M задач"
// в оглавлении — считаем то, что сервер уже прислал, ничего не изобретаем.
function readingMinutes(theory: string): number {
  const words = theory.trim().split(/\s+/).filter(Boolean).length;
  return Math.max(1, Math.round(words / 200));
}

export async function LessonDetailView({
  courseId,
  lessonId,
  step,
}: {
  courseId: string;
  lessonId: string;
  // ?step= из URL — как есть, валидируется здесь.
  step?: string;
}) {
  const session = await requireSession();

  let lesson: Awaited<ReturnType<typeof getLesson>>;
  try {
    lesson = await getLesson(session.accessToken, lessonId);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  const [course, lessonsByCourse] = await Promise.all([
    getCourse(session.accessToken, courseId),
    listLessonsByCourse(session.accessToken, courseId),
  ]);

  // Ровно одна задача на урок: уроков с несколькими задачами продукт не
  // предполагает, при нескольких берём первую.
  // Шаг «Задача» — то же рабочее место, что на странице задачи
  // (widgets/task-workspace), с теми же данными, кроме «Похожих». Сама
  // задача перечитывается одиночным GET /tasks/{id}: только в нём оценка
  // «нравится / не нравится» зрителя.
  const lessonTask = lesson.tasks[0];
  const [task, workspace] = lessonTask
    ? await Promise.all([
        getTask(session.accessToken, lessonTask.id).catch((err: unknown): Task => {
          // Задачу урока сервер уже отдал вместе с уроком — без одиночного
          // чтения просто нет оценки задачи, шаг всё равно работает.
          if (err instanceof CoreApiError && err.status === 404) return lessonTask;
          throw err;
        }),
        loadTaskWorkspace(session.accessToken, lessonTask, { withSimilar: false }),
      ])
    : [undefined, undefined];
  const latestSubmission = workspace?.latestSubmission ?? null;

  // Стартовый шаг решает сервер: явный ?step= из URL (перезагрузка, «назад»),
  // иначе «Задача», если по ней уже есть сдача (студент возвращается к
  // работе), иначе «Теория». Урок без задачи — всегда теория.
  const requested: LessonStep | null = step === "task" || step === "theory" ? step : null;
  const initialStep: LessonStep = !task ? "theory" : (requested ?? (latestSubmission ? "task" : "theory"));

  // Мягкое предупреждение о пропущенных уроках (Волна 2, Блок 3) — не замок:
  // урок открывается всегда, баннер просто честно об этом говорит (см.
  // CLAUDE.md, "Чего делать НЕ надо" — замков в оглавлении не будет).
  // Только для студента — tasks_passed в оглавлении это прогресс СМОТРЯЩЕГО,
  // у преподавателя/админа он всегда 0 и предупреждение было бы ложным.
  const lessons = lessonsByCourse.lessons;
  const currentIndex = lessons.findIndex((l) => l.id === lesson.id);
  const currentListItem = currentIndex >= 0 ? lessons[currentIndex] : undefined;
  const skipped = currentListItem && !isStaff(session) ? skippedPrereqs(lessons, currentListItem) : [];
  const nextLesson = currentIndex >= 0 ? lessons[currentIndex + 1] : undefined;

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <PageTitle
        crumb={`курсы / ${course.title.toLowerCase()}`}
        title={`Урок ${String(lesson.position).padStart(2, "0")} · ${lesson.title}`}
      />
      <LessonBody
        initialStep={initialStep}
        toc={
          <LessonTocSheet
            courseId={courseId}
            courseTitle={course.title}
            activeLessonId={lesson.id}
            lessonsByCourse={lessonsByCourse}
          />
        }
        theory={
          <article>
            <LessonPrereqBanner courseId={courseId} skipped={skipped} />
            <LessonScheduleBanner schedule={currentListItem?.schedule} />
            <div className="flex items-center gap-2.5">
              <Eyebrow tone="brand">свиток теории</Eyebrow>
              <span className="font-mono text-[11px] text-muted-foreground">
                урок {lesson.position} · {readingMinutes(lesson.theory)} мин чтения
              </span>
            </div>
            <h2 className="mt-3 font-mono text-[26px] font-bold leading-tight tracking-tight md:text-[30px]">
              {lesson.title}
            </h2>
            <Markdown className="mt-4">{lesson.theory}</Markdown>
          </article>
        }
        taskPanel={
          task && workspace ? (
            <TaskWorkspace
              {...workspace}
              task={task}
              staff={isStaff(session)}
              backLink={{ href: `/courses/${courseId}`, label: "К курсу" }}
              submissionsHref={`/courses/${courseId}/tasks/${task.id}/submissions`}
              theory={lesson.theory}
              fixedLanguage
            />
          ) : null
        }
        nextLessonHref={nextLesson ? `/courses/${courseId}/lessons/${nextLesson.id}` : null}
      />
    </div>
  );
}
