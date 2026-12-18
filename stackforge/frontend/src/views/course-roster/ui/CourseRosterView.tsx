import Link from "next/link";
import { redirect } from "next/navigation";
import { requireSession, isStaff } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { getCourse } from "@/entities/course";
import { listCourseRoster } from "@/entities/enrollment";
import { listCourseInvites, type InviteFilter } from "@/entities/invite";
import { RosterTable } from "@/widgets/roster-table";
import { InviteByEmailForm, GenerateInviteLinkButton, InviteList } from "@/features/manage-invite";
import { PageContainer, PageHeader } from "@/shared/ui";

export async function CourseRosterView({
  courseId,
  cursor,
  inviteFilter,
  invitesCursor,
}: {
  courseId: string;
  cursor?: string;
  inviteFilter: InviteFilter;
  invitesCursor?: string;
}) {
  const session = await requireSession();

  if (!isStaff(session)) {
    redirect(`/courses/${courseId}`);
  }

  const [course, roster, invites] = await Promise.all([
    getCourse(session.accessToken, courseId),
    listCourseRoster(session.accessToken, courseId, cursor),
    // Приглашения выдаёт тот, у кого на курсе есть поток (admin — любой курс);
    // у остальных преподавателей сервер отвечает 403 — блок просто не рисуется.
    listCourseInvites(session.accessToken, courseId, { state: inviteFilter, cursor: invitesCursor }).catch((err: unknown) => {
      if (err instanceof CoreApiError && err.status === 403) return null;
      throw err;
    }),
  ]);
  const teacher = session.roles.includes("teacher");

  return (
    <PageContainer className="max-w-3xl">
      <Link href={`/courses/${courseId}`} className="text-sm text-muted-foreground hover:text-foreground">
        ← {course.title}
      </Link>
      <PageHeader
        title="Ростер"
        description={
          <>
            {teacher ? "Студентов ваших потоков" : "Всего записано"}: <span className="font-mono">{roster.total_count}</span>
          </>
        }
        className="mt-2"
      />

      {invites ? (
        <div className="mb-10 flex flex-col gap-4">
          <h2 className="text-lg font-medium text-brand">Приглашения</h2>
          <InviteByEmailForm courseId={course.id} />
          <GenerateInviteLinkButton courseId={course.id} />
          <InviteList invites={invites} courseId={course.id} filter={inviteFilter} />
        </div>
      ) : (
        <p className="mb-10 text-sm text-muted-foreground">Приглашения на курс выдаёт преподаватель, у которого есть поток на этом курсе.</p>
      )}

      <RosterTable courseId={courseId} roster={roster} />
    </PageContainer>
  );
}
