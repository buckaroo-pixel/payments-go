import { requireSession } from "@/shared/session";
import { listMySubmissions } from "@/entities/submission";
import { getTask } from "@/entities/task";
import { SubmissionHistory, type TaskRef } from "@/widgets/submission-history";
import { PageContainer, PageHeader } from "@/shared/ui";

export async function MySubmissionsView({ cursor }: { cursor?: string }) {
  const session = await requireSession();
  const submissions = await listMySubmissions(session.accessToken, cursor);

  // Submission не несёт название задачи (только task_id) — подтягиваем его
  // отдельно, по одному разу на уникальную задачу в текущей странице (не на
  // каждый сабмит: пересдачи одной задачи — обычное дело).
  const uniqueTaskIds = [...new Set(submissions.items.map((s) => s.task_id))];
  const taskEntries = await Promise.all(
    uniqueTaskIds.map(async (taskId): Promise<[number, TaskRef] | null> => {
      try {
        const task = await getTask(session.accessToken, taskId);
        return [taskId, { courseId: task.course_id, title: task.title }];
      } catch {
        return null;
      }
    }),
  );
  const taskRefs = new Map(taskEntries.filter((entry) => entry !== null));

  return (
    <PageContainer className="max-w-3xl">
      <PageHeader
        description={
          <>
            Всего: <span className="font-mono">{submissions.total_count}</span>
          </>
        }
      />
      <SubmissionHistory submissions={submissions} taskRefs={taskRefs} />
    </PageContainer>
  );
}
