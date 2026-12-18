import Link from "next/link";
import { ListChecks } from "lucide-react";
import type { Task } from "@/entities/task";
import { EmptyState } from "@/shared/ui";

export function TaskList({ courseId, tasks }: { courseId: string | number; tasks: Task[] }) {
  if (tasks.length === 0) {
    return <EmptyState icon={ListChecks} title="Задач пока нет" description="Они появятся здесь, как только преподаватель их добавит." />;
  }

  return (
    <ul className="flex flex-col gap-2">
      {tasks.map((t) => (
        <li key={t.id}>
          <Link
            href={`/courses/${courseId}/tasks/${t.id}`}
            className="flex items-center justify-between rounded-lg border border-border bg-surface px-4 py-3 hover:border-brand"
          >
            <span className="font-medium">{t.title}</span>
            <span className="font-mono text-xs text-muted-foreground">
              {t.check_mode === "manual" ? "ручная проверка" : "автопроверка"}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
