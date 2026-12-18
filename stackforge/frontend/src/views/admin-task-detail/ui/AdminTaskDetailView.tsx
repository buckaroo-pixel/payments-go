import Link from "next/link";
import { notFound } from "next/navigation";
import { FileX } from "lucide-react";
import { requireSession } from "@/shared/session";
import { getTask, listTestCases } from "@/entities/task";
import { listLessonsByCourse } from "@/entities/lesson";
import { CoreApiError } from "@/shared/api";
import { EditTaskForm, DeleteTaskButton, TaskShowcaseForm } from "@/features/manage-task";
import { CreateTestCaseForm, TestCaseRow } from "@/features/manage-test-case";
import { PageContainer, PageHeader, EmptyState } from "@/shared/ui";
import { Eyebrow } from "@/shared/ui/kit";

export async function AdminTaskDetailView({ taskId }: { taskId: string }) {
  const session = await requireSession();

  let task;
  try {
    task = await getTask(session.accessToken, taskId);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  const [lessonsByCourse, testCases] = await Promise.all([
    task.course_id !== undefined ? listLessonsByCourse(session.accessToken, task.course_id) : Promise.resolve(undefined),
    task.type === "code_judge" ? listTestCases(session.accessToken, task.id) : Promise.resolve([]),
  ]);
  const lessons = lessonsByCourse?.lessons;

  const backHref = task.course_id !== undefined ? `/admin/courses/${task.course_id}` : "/admin/missions";

  return (
    <PageContainer className="max-w-3xl">
      <Link href={backHref} className="text-sm text-muted-foreground hover:text-foreground">
        ← Назад
      </Link>
      <PageHeader title={task.title} className="mt-2" />

      <div className="flex flex-col gap-10">
        <div className="flex flex-col gap-3">
          <EditTaskForm task={task} lessons={lessons} />
          <DeleteTaskButton taskId={task.id} redirectTo={backHref} />
        </div>

        <section>
          {/* Тир и теги — витрина каталога, не содержимое задачи: свои
              эндпоинты и своя (outline) кнопка, ember остаётся за "Сохранить"
              формы выше. */}
          <Eyebrow tone="brand" className="mb-3">
            витрина каталога
          </Eyebrow>
          <TaskShowcaseForm task={task} />
        </section>

        {task.type === "code_judge" && (
          <div>
            <Eyebrow tone="brand" className="mb-4">
              тест-кейсы
            </Eyebrow>
            {testCases.length === 0 ? (
              <EmptyState icon={FileX} title="Тест-кейсов пока нет" className="mb-4" />
            ) : (
              <ul className="mb-4 flex flex-col gap-2">
                {testCases.map((tc) => (
                  <TestCaseRow key={tc.id} testCase={tc} taskId={task.id} />
                ))}
              </ul>
            )}
            <CreateTestCaseForm taskId={task.id} />
          </div>
        )}
      </div>
    </PageContainer>
  );
}
