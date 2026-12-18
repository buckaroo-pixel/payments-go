import Link from "next/link";
import { Inbox } from "lucide-react";
import type { Page } from "@/shared/api";
import { submissionStatusLabel, type Submission } from "@/entities/submission";
import { EmptyState } from "@/shared/ui";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

export interface TaskRef {
  // courseId — отсутствует у миссии додзё вне курса.
  courseId?: number;
  title: string;
}

export function SubmissionHistory({
  submissions,
  taskRefs,
}: {
  submissions: Page<Submission>;
  taskRefs: Map<number, TaskRef>;
}) {
  if (submissions.items.length === 0) {
    return <EmptyState icon={Inbox} title="Сабмитов пока нет" description="Решите задачу, и попытка появится здесь." />;
  }

  return (
    <>
      <table className="w-full overflow-hidden rounded-lg border border-border bg-surface text-sm">
        <thead className="border-b border-border bg-surface-muted text-left text-xs uppercase text-muted-foreground">
          <tr>
            <th className="px-4 py-3 font-medium">Задача</th>
            <th className="px-4 py-3 font-medium">Статус</th>
            <th className="px-4 py-3 font-medium">Результат</th>
            <th className="px-4 py-3 font-medium">Отправлено</th>
          </tr>
        </thead>
        <tbody>
          {submissions.items.map((s) => {
            const task = taskRefs.get(s.task_id);
            return (
              <tr key={s.id} className="border-b border-border last:border-0">
                <td className="px-4 py-3">
                  {task ? (
                    <Link
                      href={task.courseId ? `/courses/${task.courseId}/tasks/${s.task_id}` : `/missions/${s.task_id}`}
                      className="font-medium text-brand hover:opacity-80"
                    >
                      {task.title}
                    </Link>
                  ) : (
                    `Задача #${s.task_id}`
                  )}
                </td>
                <td
                  className={
                    s.status === "passed"
                      ? "px-4 py-3 text-success"
                      : s.status === "failed"
                        ? "px-4 py-3 text-danger"
                        : "px-4 py-3 text-muted-foreground"
                  }
                >
                  {submissionStatusLabel[s.status]}
                </td>
                <td className="max-w-xs truncate px-4 py-3 text-muted-foreground">{s.output ?? "—"}</td>
                <td className="px-4 py-3 font-mono text-xs text-muted-foreground">
                  <LocalDateTime value={s.created_at} />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>

      {submissions.next_cursor && (
        <div className="mt-4 text-right">
          <Link
            href={`/me/submissions?cursor=${submissions.next_cursor}`}
            className="text-sm font-medium text-brand hover:opacity-80"
          >
            Показать ещё →
          </Link>
        </div>
      )}
    </>
  );
}
