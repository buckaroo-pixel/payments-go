import { notFound } from "next/navigation";
import { BookOpen, ListChecks } from "lucide-react";
import { requireSession, isStaff, hasRole } from "@/shared/session";
import { getCourse, type Course, type EnrollMode } from "@/entities/course";
import { listTasksByCourse } from "@/entities/task";
import { findNextLesson, listLessonsByCourse } from "@/entities/lesson";
import { listMyEnrollments } from "@/entities/enrollment";
import { getLeaderboard } from "@/entities/leaderboard";
import { getMe } from "@/entities/user";
import { getMyOrder, getPaymentsEnabled } from "@/entities/order";
import { CoreApiError } from "@/shared/api";
import { TaskList } from "@/widgets/task-list";
import { LessonList } from "@/widgets/lesson-list";
import { CourseHero } from "@/widgets/course-hero";
import { CourseReviews } from "@/widgets/course-reviews";
import { LeaderboardWidget } from "@/widgets/leaderboard";
import { Markdown, PageContainer } from "@/shared/ui";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";

export async function CourseDetailView({ courseId, justPaid = false }: { courseId: string; justPaid?: boolean }) {
  const session = await requireSession();

  let course: Course;
  try {
    course = await getCourse(session.accessToken, courseId);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  // Приём оплаты нужен только платному платформенному курсу; остальным — не спрашиваем.
  const paymentsEnabled = course.audience === "platform" && course.price_rub > 0 ? await getPaymentsEnabled(session.accessToken) : false;
  const [lessonsByCourse, leaderboard, me, enrollments] = await Promise.all([
    listLessonsByCourse(session.accessToken, courseId),
    getLeaderboard(session.accessToken, courseId),
    getMe(session.accessToken),
    listMyEnrollments(session.accessToken),
  ]);
  // Задачи курса сервер отдаёт только записанным (и преподавателям): тем, кто
  // пришёл по витрине, виден лишь план курса.
  const canSeeTasks = isStaff(session) || enrollments.some((e) => e.course_id === course.id);
  const tasks = canSeeTasks ? await listTasksByCourse(session.accessToken, courseId) : [];
  const lessons = [...lessonsByCourse.lessons].sort((a, b) => a.position - b.position);
  const nextLesson = findNextLesson(lessons);
  // Процент — из записи студента (единственный писатель — сервер); у преподавателя записи нет.
  const enrollment = enrollments.find((e) => e.course_id === course.id);
  const progress = enrollment?.progress;

  // Задачи, привязанные к уроку, показаны внутри самого урока (теория +
  // практика вместе, см. LessonDetailView) — здесь только те, что сами по
  // себе, вне уроков (как было до "Фазы 3").
  const looseTasks = tasks.filter((t) => t.lesson_id === undefined);

  const staff = isStaff(session);
  // Как зритель может попасть на курс, если ещё не записан (тот же расчёт, что
  // у витрины, GET /courses/catalog → enroll_mode).
  const enrollMode: EnrollMode =
    course.state !== "live" ? "closed" : course.audience === "platform" ? (course.price_rub === 0 ? "open" : paymentsEnabled ? "buy" : "paid") : "invite";
  // Незавершённая оплата: ссылка «Продолжить оплату» в шапке.
  const pendingOrder = enrollMode === "buy" && !enrollment ? await getMyOrder(session.accessToken, courseId) : null;
  const lessonsDone = lessons.filter((l) => l.has_tasks && l.tasks_passed >= l.tasks_total).length;

  return (
    <PageContainer>
      {justPaid && (
        <p role="status" className="mb-6 rounded border border-success/40 px-4 py-3 text-sm">
          {enrollment
            ? "Оплата получена — доступ к курсу открыт. Приятной учёбы!"
            : "Оплата получена, подтверждение от платёжной системы обычно приходит за минуту. Обновите страницу — доступ откроется."}
        </p>
      )}
      <CourseHero
        course={course}
        lessons={lessons}
        tasksTotal={lessonsByCourse.course_tasks_total}
        tasksPassed={lessonsByCourse.course_tasks_passed}
        progress={progress}
        nextLesson={nextLesson}
        staff={staff}
        enrollMode={enrollMode}
        pendingCheckoutUrl={pendingOrder?.status === "pending" ? pendingOrder.checkout_url : undefined}
        certificate={course.audience === "platform" && enrollment?.completed_at != null}
      />

      <div className="grid grid-cols-1 gap-8 lg:grid-cols-[minmax(0,2fr)_minmax(280px,1fr)]">
        <div className="flex min-w-0 flex-col gap-8">
          <div>
            <div className="mb-4 flex items-center gap-2">
              <BookOpen className="size-4 text-brand" aria-hidden />
              <h2 className="font-mono text-[15px] font-bold">Программа курса</h2>
              {!staff && lessons.some((l) => l.has_tasks) && (
                <span className="ml-auto font-mono text-[12px] text-muted-foreground">
                  пройдено {lessonsDone} из {lessons.filter((l) => l.has_tasks).length}
                </span>
              )}
            </div>
            <LessonList courseId={courseId} lessons={lessons} modules={lessonsByCourse.modules} nextLessonId={staff ? null : (nextLesson?.id ?? null)} />
          </div>

          {looseTasks.length > 0 && (
            <div>
              <div className="mb-4 flex items-center gap-2">
                <ListChecks className="size-4 text-brand" aria-hidden />
                <h2 className="font-mono text-[15px] font-bold">Дополнительные задачи</h2>
              </div>
              <TaskList courseId={courseId} tasks={looseTasks} />
            </div>
          )}

          {course.audience === "platform" && course.state !== "draft" && (
            <CourseReviews
              accessToken={session.accessToken}
              courseId={course.id}
              canReview={enrollment !== undefined && (progress ?? 0) > 0}
              admin={hasRole(session, "admin")}
            />
          )}
        </div>

        <aside className="flex min-w-0 flex-col gap-4 lg:sticky lg:top-20 lg:self-start">
          {course.description && (
            <Card>
              <CardContent className="p-4">
                <Eyebrow className="mb-3">о курсе</Eyebrow>
                <Markdown className="text-[13.5px] text-muted-foreground">{course.description}</Markdown>
              </CardContent>
            </Card>
          )}
          <Card>
            <CardContent className="p-4">
              <Eyebrow className="mb-3">лидерборд курса</Eyebrow>
              <LeaderboardWidget entries={leaderboard} currentUserId={me.id} tasks={tasks} />
            </CardContent>
          </Card>
        </aside>
      </div>
    </PageContainer>
  );
}
