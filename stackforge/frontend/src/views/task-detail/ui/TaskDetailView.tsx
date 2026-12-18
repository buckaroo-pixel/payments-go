import { notFound } from "next/navigation";
import { requireSession, isStaff } from "@/shared/session";
import { getTask } from "@/entities/task";
import { CoreApiError } from "@/shared/api";
import type { Task } from "@/entities/task";
import { PageTitle } from "@/widgets/app-shell";
import { TaskWorkspace, loadTaskWorkspace } from "@/widgets/task-workspace";

// Страница задачи (миссия додзё или задача курса) — рабочее место в духе
// LeetCode (см. widgets/task-workspace): описание, решения других, свои
// попытки и дискуссия слева, редактор/терминал справа, тесты в шторке,
// «Запустить/Отправить» в полосе шторки. Экран full-bleed (см. PageTransition)
// и целиком не прокручивается — прокручиваются блоки.
export async function TaskDetailView({
  courseId,
  taskId,
}: {
  // courseId — отсутствует у миссии додзё вне курса.
  courseId?: string;
  taskId: string;
}) {
  const session = await requireSession();

  let task: Task;
  try {
    task = await getTask(session.accessToken, taskId);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  const data = await loadTaskWorkspace(session.accessToken, task, { withSimilar: true });

  return (
    <>
      <PageTitle crumb={courseId ? "курсы / задача" : "додзё / миссии"} title={task.title} />
      <TaskWorkspace
        {...data}
        task={task}
        staff={isStaff(session)}
        backLink={courseId ? { href: `/courses/${courseId}`, label: "К курсу" } : { href: "/missions", label: "Миссии" }}
        submissionsHref={courseId ? `/courses/${courseId}/tasks/${taskId}/submissions` : `/missions/${taskId}/submissions`}
      />
    </>
  );
}
