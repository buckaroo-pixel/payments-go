import Link from "next/link";
import { redirect } from "next/navigation";
import { requireSession, isStaff } from "@/shared/session";
import { getTask } from "@/entities/task";
import { listSubmissionsByTask, type Submission } from "@/entities/submission";
import { listCourseRoster } from "@/entities/enrollment";
import { SubmissionReview, type ReviewItem } from "@/widgets/submission-review";
import { PageContainer } from "@/shared/ui";

// Совпадает с pagination.MaxLimit на core-api (backend/core-api/internal/
// pagination/pagination.go) — большего сервер всё равно не отдаст. Очередь
// ручной проверки и история попыток одного студента по одной задаче на
// практике маленькие (десятки, не тысячи) — одной страницы достаточно,
// отдельного "показать ещё" в этом экране нет (в отличие от старого,
// табличного).
const FETCH_LIMIT = 100;

export async function TaskSubmissionsView({
  courseId,
  taskId,
  studentId,
}: {
  // courseId — отсутствует у миссии додзё вне курса: там нет энролла и
  // ростера, имя студента не разрешить, показываем "#id" (см. ниже).
  courseId?: string;
  taskId: string;
  // studentId — сузить очередь до попыток одного студента (ссылка
  // "посмотреть попытки" из колонки внимания в потоке, см. widgets/group-roster).
  // Без него — обычная очередь ручной проверки по задаче.
  studentId?: string;
}) {
  const session = await requireSession();
  if (!isStaff(session)) {
    redirect(courseId ? `/courses/${courseId}` : `/missions/${taskId}`);
  }

  const [task, roster] = await Promise.all([
    getTask(session.accessToken, taskId),
    courseId ? listCourseRoster(session.accessToken, courseId, undefined, FETCH_LIMIT) : Promise.resolve(null),
  ]);
  const studentNames = new Map(roster?.items.map((e) => [e.user_id, e.display_name || e.email]) ?? []);
  const nameFor = (userId: number) => studentNames.get(userId) ?? `#${userId}`;

  const items = studentId
    ? await buildStudentHistory(session.accessToken, taskId, studentId, nameFor)
    : await buildReviewQueue(session.accessToken, taskId, nameFor);

  const backHref = courseId ? `/courses/${courseId}/tasks/${taskId}` : `/missions/${taskId}`;

  return (
    <PageContainer className="flex min-h-0 flex-1 flex-col">
      <Link href={backHref} className="mb-4 text-sm text-muted-foreground hover:text-foreground">
        ← {task.title}
      </Link>
      <SubmissionReview task={task} items={items} />
    </PageContainer>
  );
}

// buildReviewQueue — только manual_review, от старой работы к новой: то же
// правило приоритета, что и в очереди потока (см. groups, ReviewQueue —
// ListPendingReview там же ORDER BY created_at ASC). listSubmissionsByTask
// без фильтра по студенту отдаёт DESC (новые сначала, обычная история) —
// здесь переворачиваем сами: это порядок отображения уже готового списка,
// не отдельное бизнес-правило, которое стоило бы тащить на бэкенд ещё раз.
async function buildReviewQueue(
  accessToken: string,
  taskId: string,
  nameFor: (userId: number) => string,
): Promise<ReviewItem[]> {
  const page = await listSubmissionsByTask(accessToken, taskId, { status: "manual_review", limit: FETCH_LIMIT });
  const queue = [...page.items].reverse();

  return Promise.all(
    queue.map(async (submission) => {
      const history = await listSubmissionsByTask(accessToken, taskId, { userId: submission.user_id, limit: FETCH_LIMIT });
      return toReviewItem(submission, history.items, history.total_count, nameFor);
    }),
  );
}

// buildStudentHistory — все попытки одного студента по задаче, новые
// сначала (см. entities/submission, listSubmissionsByTask — DESC по
// умолчанию, тот же порядок, что и раньше в этом же эндпоинте).
async function buildStudentHistory(
  accessToken: string,
  taskId: string,
  studentId: string,
  nameFor: (userId: number) => string,
): Promise<ReviewItem[]> {
  const page = await listSubmissionsByTask(accessToken, taskId, { userId: studentId, limit: FETCH_LIMIT });
  return page.items.map((submission) => toReviewItem(submission, page.items, page.total_count, nameFor));
}

function toReviewItem(
  submission: Submission,
  historyDesc: Submission[],
  total: number,
  nameFor: (userId: number) => string,
): ReviewItem {
  const index = historyDesc.findIndex((s) => s.id === submission.id);
  const attemptNumber = index === -1 ? total : total - index;
  return { submission, studentName: nameFor(submission.user_id), attemptNumber, attemptsTotal: total };
}
