import { notFound } from "next/navigation";
import { requireSession, isStaff, hasRole } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { getGroup, getGroupSummary, getGroupRoster, getGroupReviewQueue, type RosterView } from "@/entities/group";
import { listGroupCourseRequests } from "@/entities/course-request";
import { GroupCourseRequests } from "@/widgets/group-course-requests";
import { getMe } from "@/entities/user";
import { GroupRoster } from "@/widgets/group-roster";
import { ReviewQueue } from "@/widgets/review-queue";
import { GroupAttention } from "@/widgets/group-attention";
import { ChangeOwnerDialog, DeleteGroupDialog } from "@/features/manage-group";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";

// Сколько заявок на правку курса помещается в боковую карточку потока.
const COURSE_REQUESTS_PAGE = 4;

// Очередь проверки и заявки — страницами (общая пагинация core-api), у
// каждой свой курсор в URL: ?queue_cursor= и ?requests_cursor=.
export async function GroupDetailView({
  groupId,
  queueCursor,
  requestsCursor,
  rosterView,
}: {
  groupId: string;
  queueCursor?: string;
  requestsCursor?: string;
  // Вид ростера из адреса (поиск, состояние, порядок) — см. parseRosterView.
  rosterView: RosterView;
}) {
  const session = await requireSession();
  if (!isStaff(session)) notFound();

  let group;
  try {
    group = await getGroup(session.accessToken, groupId);
  } catch (err) {
    if (err instanceof CoreApiError && (err.status === 404 || err.status === 403)) notFound();
    throw err;
  }

  const [summary, roster, queue, requests] = await Promise.all([
    getGroupSummary(session.accessToken, groupId),
    getGroupRoster(session.accessToken, groupId),
    getGroupReviewQueue(session.accessToken, groupId, queueCursor),
    listGroupCourseRequests(session.accessToken, groupId, { cursor: requestsCursor, limit: COURSE_REQUESTS_PAGE }),
  ]);

  const nicknameByUserId = new Map(roster.map((r) => [r.user_id, r.nickname]));
  // Создать/удалить/передать поток — только admin; добавить и убрать
  // студента может и преподаватель-владелец (см. groups command).
  const isAdmin = hasRole(session, "admin");
  const me = await getMe(session.accessToken);
  const canAddMembers = isAdmin || group.owner_id === me.id;

  return (
    <>
      <div className="flex min-h-0 flex-1 flex-col gap-4 xl:flex-row">
        <div className="flex min-w-0 flex-1 flex-col gap-4 xl:min-h-0">
          <Card>
            <CardContent className="flex flex-col items-start gap-5 p-5 md:flex-row md:items-center">
              <div className="min-w-0 flex-1">
                <Eyebrow tone="brand">поток · {group.term}</Eyebrow>
                <div className="mt-2 font-mono text-[19px] font-bold tracking-tight">{group.name}</div>
                <p className="mt-1.5 font-mono text-[12px] text-muted-foreground">
                  {group.institution} · {summary.member_count} студентов
                </p>
                {isAdmin && (
                  <div className="mt-3 flex flex-wrap items-center gap-2">
                    <ChangeOwnerDialog groupId={group.id} ownerId={group.owner_id} />
                    <DeleteGroupDialog groupId={group.id} groupName={group.name} />
                  </div>
                )}
              </div>
              <div className="grid w-full shrink-0 grid-cols-3 divide-x rounded-md border md:w-auto">
                <div className="px-4 py-3">
                  <Eyebrow className="mb-1.5">средний прогресс</Eyebrow>
                  <div className="font-mono text-[19px] leading-none">{summary.average_progress}%</div>
                </div>
                <div className="px-4 py-3">
                  <Eyebrow className="mb-1.5">сдано задач</Eyebrow>
                  <div className="font-mono text-[19px] leading-none">{summary.solved_total}</div>
                </div>
                <div className="px-4 py-3">
                  <Eyebrow className="mb-1.5">на проверке</Eyebrow>
                  <div className={`font-mono text-[19px] leading-none ${summary.in_review_count > 0 ? "text-state" : ""}`}>
                    {summary.in_review_count}
                  </div>
                </div>
              </div>
            </CardContent>
          </Card>

          <GroupRoster groupId={group.id} courseId={group.course_id} roster={roster} view={rosterView} canAddMembers={canAddMembers} />
        </div>

        <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[340px]">
          <ReviewQueue groupId={group.id} courseId={group.course_id} queue={queue} nicknameByUserId={nicknameByUserId} />
          <GroupCourseRequests groupId={group.id} requests={requests} />
          <GroupAttention groupId={group.id} hasMembers={roster.length > 0} topEntry={roster[0]} />
        </div>
      </div>
    </>
  );
}
