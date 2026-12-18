import { notFound } from "next/navigation";
import { requireSession } from "@/shared/session";
import { getCourse } from "@/entities/course";
import { getLesson } from "@/entities/lesson";
import { listTestCases } from "@/entities/task";
import { CoreApiError } from "@/shared/api";
import { ConstructorWizard } from "@/widgets/lesson-constructor";
import { getControlRunStatus } from "@/features/lesson-constructor/api/lesson-constructor";

// Конструктор урока — гид по тем же реальным действиям, что уже делают
// features/manage-lesson|task|test-case (см. AdminCourseDetailView/
// AdminTaskDetailView) — не новый слой данных, только новая раскладка
// вокруг них (см. CLAUDE.md, "Шаг 7"). Старая отдельная страница
// урока (AdminLessonDetailView) удалена — этот мастер её заменяет
// целиком, не дополняет. Публикации как
// отдельного шлюза нет: у core.tasks нет поля "проверено"/"опубликовано", а
// три контрольных прогона в изолированной песочнице без побочных сабмитов —
// такая же честная невозможность, как полоса соперника в дуэли. Шаг
// "Публикация" — обзор уже сохранённого, а не переключатель.
export async function ConstructorView({ courseId, lessonId }: { courseId?: string; lessonId?: string }) {
  const session = await requireSession();

  if (!courseId && !lessonId) notFound();

  let lesson: Awaited<ReturnType<typeof getLesson>> | null = null;
  if (lessonId) {
    try {
      lesson = await getLesson(session.accessToken, lessonId);
    } catch (err) {
      if (err instanceof CoreApiError && err.status === 404) notFound();
      throw err;
    }
  }

  const resolvedCourseId = lesson ? String(lesson.course_id) : courseId!;
  let course: Awaited<ReturnType<typeof getCourse>>;
  try {
    course = await getCourse(session.accessToken, resolvedCourseId);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  // Ровно одна задача на урок (см. CLAUDE.md, "Шаг 3") — если она уже есть,
  // мастер её и редактирует, а не создаёт вторую.
  const task = lesson?.tasks[0] ?? null;
  const testCases = task && task.type === "code_judge" ? await listTestCases(session.accessToken, task.id) : [];

  // Состояние контрольных прогонов — здесь, на сервере, а не запросом из
  // клиента при монтировании (React #441, см. ConstructorWizard).
  const controlRuns = task?.requires_verification ? ((await getControlRunStatus(task.id)).status ?? null) : null;

  return (
    <ConstructorWizard course={course} initialLesson={lesson} initialTask={task} initialTestCases={testCases} initialControlRuns={controlRuns} />
  );
}
