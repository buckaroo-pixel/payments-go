import { notFound } from "next/navigation";
import { BookOpen } from "lucide-react";
import { requireSession, isStaff } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { getGroupSchedule } from "@/entities/group";
import { ScheduleEditor } from "@/widgets/group-schedule";
import { EmptyState, PageHeader } from "@/shared/ui";

// Расписание потока: даты открытия и сроки уроков. Видит и правит владелец потока
// или admin (как журнал).
export async function GroupScheduleView({ groupId }: { groupId: string }) {
  const session = await requireSession();
  if (!isStaff(session)) notFound();

  let schedule;
  try {
    schedule = await getGroupSchedule(session.accessToken, groupId);
  } catch (err) {
    if (err instanceof CoreApiError && (err.status === 404 || err.status === 403)) notFound();
    throw err;
  }
  const g = schedule.group;

  return (
    <>
      <PageHeader title={g.name} description={`${g.institution} · ${g.term}`} />
      {schedule.lessons.length === 0 ? (
        <EmptyState
          icon={BookOpen}
          title="В курсе пока нет уроков"
          description="Расписание строится по урокам курса — оно появится, как только в курсе будут опубликованные уроки."
        />
      ) : (
        <ScheduleEditor groupId={g.id} schedule={schedule} />
      )}
    </>
  );
}
