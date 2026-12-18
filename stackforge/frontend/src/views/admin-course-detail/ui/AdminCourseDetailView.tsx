import Link from "next/link";
import { notFound } from "next/navigation";
import { BookOpen, ListChecks } from "lucide-react";
import { requireSession } from "@/shared/session";
import { getCourse, CourseTypeBadge, CourseStateBadge } from "@/entities/course";
import { listTasksByCourse } from "@/entities/task";
import { listLessonsByCourse } from "@/entities/lesson";
import { CoreApiError } from "@/shared/api";
import {
  EditCourseForm,
  DeleteCourseButton,
  DuplicateCourseButton,
  ExportCourseButton,
  CourseStateActions,
  GrantAccessForm,
  BulkAccessForm,
} from "@/features/manage-course";
import { CreateTaskForm } from "@/features/manage-task";
import { LessonStructureEditor } from "@/features/manage-lesson";
import { PageContainer, PageHeader, EmptyState } from "@/shared/ui";
import { Button } from "@/shared/ui/button";

export async function AdminCourseDetailView({ courseId, copiedUnverified = null }: { courseId: string; copiedUnverified?: number | null }) {
  const session = await requireSession();

  let course;
  try {
    course = await getCourse(session.accessToken, courseId);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  const [lessonsByCourse, tasks] = await Promise.all([
    listLessonsByCourse(session.accessToken, courseId),
    listTasksByCourse(session.accessToken, courseId),
  ]);
  const lessons = lessonsByCourse.lessons;
  // Задачи, привязанные к уроку, редактируются в мастере (см.
  // widgets/lesson-constructor) — здесь только те, что сами по себе.
  const looseTasks = tasks.filter((t) => t.lesson_id === undefined);

  return (
    <PageContainer className="max-w-3xl">
      <Link href="/admin/courses" className="text-sm text-muted-foreground hover:text-foreground">
        ← Все курсы
      </Link>
      <PageHeader
        title={
          <span className="flex items-center gap-3">
            {course.title}
            <CourseTypeBadge type={course.type} />
            <CourseStateBadge state={course.state} />
          </span>
        }
        className="mt-2"
      />

      {copiedUnverified !== null && (
        <p className="mb-6 rounded border border-state/40 bg-state-soft px-4 py-3 text-sm">
          Это копия курса: черновик с теми же уроками и задачами.
          {copiedUnverified > 0 &&
            ` Задачи с автопроверкой (${copiedUnverified}) не покажутся студентам, пока по ним не пройдут контрольные прогоны.`}
        </p>
      )}

      <div className="flex flex-col gap-10">
        <div className="flex flex-col gap-3">
          <EditCourseForm course={course} />
          <div className="flex items-center gap-3">
            <CourseStateActions courseId={course.id} state={course.state} />
            <DuplicateCourseButton courseId={course.id} />
            <ExportCourseButton courseId={course.id} />
            <DeleteCourseButton courseId={course.id} />
          </div>
        </div>

        {course.state !== "draft" && (
          <div>
            <h2 className="mb-1 text-lg font-medium text-brand">Доступ</h2>
            <p className="mb-3 text-sm text-muted-foreground">
              {course.audience === "platform" && course.price_rub > 0
                ? "Платный курс: после оплаты запишите человека по нику или почте."
                : "Запишите человека на курс по нику или почте."}
            </p>
            <div className="flex flex-col gap-5">
              <GrantAccessForm courseId={course.id} />
              <BulkAccessForm courseId={course.id} />
            </div>
          </div>
        )}

        <div>
          <h2 className="mb-4 text-lg font-medium text-brand">Уроки</h2>
          {lessons.length === 0 ? (
            <EmptyState icon={BookOpen} title="Уроков пока нет" className="mb-4" />
          ) : (
            <LessonStructureEditor
              courseId={course.id}
              lessons={lessons.map((l) => ({ id: l.id, title: l.title, state: l.state, module_id: l.module_id }))}
              modules={lessonsByCourse.modules}
            />
          )}
          <Button variant="outline" asChild>
            <Link href={`/admin/constructor?courseId=${course.id}`}>Конструктор урока</Link>
          </Button>
        </div>

        <div>
          <h2 className="mb-4 text-lg font-medium text-brand">Задачи вне уроков</h2>
          {looseTasks.length === 0 ? (
            <EmptyState icon={ListChecks} title="Таких задач нет" className="mb-4" />
          ) : (
            <ul className="mb-4 flex flex-col gap-2">
              {looseTasks.map((t) => (
                <li key={t.id}>
                  <Link
                    href={`/admin/tasks/${t.id}`}
                    className="flex items-center justify-between rounded-lg border border-border bg-surface px-4 py-3 hover:border-brand"
                  >
                    <span>{t.title}</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
          <CreateTaskForm courseId={course.id} courseType={course.type} lessons={lessons} />
        </div>
      </div>
    </PageContainer>
  );
}
