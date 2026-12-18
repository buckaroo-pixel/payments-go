import Link from "next/link";
import { notFound } from "next/navigation";
import { ListChecks, Users } from "lucide-react";
import { requireSession, isStaff } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { getGroupJournal } from "@/entities/group";
import { DownloadJournalButton } from "@/features/export-journal";
import { JournalTable } from "@/widgets/group-journal";
import { EmptyState, PageHeader } from "@/shared/ui";
import { Button } from "@/shared/ui/button";

// Обозначения ячеек — над таблицей, чтобы журнал читался без подсказок.
const LEGEND = [
  { mark: "✓", cls: "text-success", text: "зачтено" },
  { mark: "◷", cls: "text-state", text: "на проверке" },
  { mark: "✕", cls: "text-destructive", text: "не зачтено, число попыток" },
  { mark: "·", cls: "text-muted-foreground", text: "не приступал" },
];

// Пометки расписания — только когда у потока заданы сроки уроков.
const LEGEND_SCHEDULE = [
  { mark: "!", cls: "text-state", text: "срок урока прошёл, не сдано" },
  { mark: "✓", cls: "text-success opacity-50", text: "сдано после срока" },
];

export async function GroupJournalView({ groupId }: { groupId: string }) {
  const session = await requireSession();
  if (!isStaff(session)) notFound();

  let journal;
  try {
    journal = await getGroupJournal(session.accessToken, groupId);
  } catch (err) {
    if (err instanceof CoreApiError && (err.status === 404 || err.status === 403)) notFound();
    throw err;
  }
  const g = journal.group;

  return (
    <>
      <PageHeader
        title={g.name}
        description={`${g.institution} · ${g.term} · ${journal.course_title}`}
        actions={journal.rows.length > 0 && journal.task_count > 0 ? <DownloadJournalButton groupId={g.id} /> : undefined}
      />

      {journal.rows.length === 0 ? (
        <EmptyState
          icon={Users}
          title="В потоке пока нет студентов"
          description="Добавьте студентов или отправьте приглашения — журнал заполнится по их сдачам."
          action={
            <Button variant="outline" asChild>
              <Link href={`/groups/${g.id}`}>К составу потока</Link>
            </Button>
          }
        />
      ) : journal.task_count === 0 ? (
        <EmptyState icon={ListChecks} title="В курсе пока нет задач" description="Столбцы журнала — задачи курса; появятся, как только в уроках будут задачи." />
      ) : (
        <>
          <ul className="mb-3 flex flex-wrap gap-x-5 gap-y-1 text-[12.5px] text-muted-foreground">
            {[...LEGEND, ...(journal.sections.some((s) => s.due_at) ? LEGEND_SCHEDULE : [])].map((l) => (
              <li key={l.text} className="flex items-center gap-1.5">
                <span className={`font-mono ${l.cls}`}>{l.mark}</span>
                {l.text}
              </li>
            ))}
          </ul>
          <JournalTable journal={journal} />
        </>
      )}
    </>
  );
}
