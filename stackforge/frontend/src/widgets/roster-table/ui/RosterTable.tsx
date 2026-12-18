import Link from "next/link";
import { Users } from "lucide-react";
import type { Page } from "@/shared/api";
import type { RosterEntry } from "@/entities/enrollment";
import { UserAvatar } from "@/entities/avatar";
import { EmptyState } from "@/shared/ui";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

export function RosterTable({
  courseId,
  roster,
}: {
  courseId: string | number;
  roster: Page<RosterEntry>;
}) {
  if (roster.items.length === 0) {
    return <EmptyState icon={Users} title="На курс пока никто не записан" description="Студенты появятся здесь после энролла." />;
  }

  return (
    <>
      <table className="w-full overflow-hidden rounded-lg border border-border bg-surface text-sm">
        <thead className="border-b border-border bg-surface-muted text-left text-xs uppercase text-muted-foreground">
          <tr>
            <th className="px-4 py-3 font-medium">Студент</th>
            <th className="px-4 py-3 font-medium">Прогресс</th>
            <th className="px-4 py-3 font-medium">Записан</th>
          </tr>
        </thead>
        <tbody>
          {roster.items.map((entry) => (
            <tr key={entry.id} className="border-b border-border last:border-0">
              <td className="px-4 py-3">
                <div className="flex items-center gap-3">
                  <UserAvatar userId={entry.user_id} />
                  <div className="min-w-0">
                    <div>{entry.display_name || entry.email}</div>
                    <div className="text-xs text-muted-foreground">{entry.email}</div>
                  </div>
                </div>
              </td>
              <td className="px-4 py-3 font-mono">{entry.progress}%</td>
              <td className="px-4 py-3 font-mono text-xs text-muted-foreground">
                <LocalDateTime value={entry.enrolled_at} options={{ dateStyle: "short" }} />
              </td>
            </tr>
          ))}
        </tbody>
      </table>

      {roster.next_cursor && (
        <div className="mt-4 text-right">
          <Link
            href={`/courses/${courseId}/roster?cursor=${roster.next_cursor}`}
            className="text-sm font-medium text-brand hover:opacity-80"
          >
            Показать ещё →
          </Link>
        </div>
      )}
    </>
  );
}
