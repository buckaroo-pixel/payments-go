import Link from "next/link";
import { notFound } from "next/navigation";
import { BarChart3, Users } from "lucide-react";
import { requireSession, isStaff } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { getGroupAnalytics } from "@/entities/group";
import { GroupAnalyticsPanel } from "@/widgets/group-analytics";
import { EmptyState, PageHeader } from "@/shared/ui";
import { Button } from "@/shared/ui/button";

export async function GroupAnalyticsView({ groupId }: { groupId: string }) {
  const session = await requireSession();
  if (!isStaff(session)) notFound();

  let analytics;
  try {
    analytics = await getGroupAnalytics(session.accessToken, groupId);
  } catch (err) {
    if (err instanceof CoreApiError && (err.status === 404 || err.status === 403)) notFound();
    throw err;
  }
  const g = analytics.group;
  const started = analytics.tasks.some((t) => t.attempted > 0);

  return (
    <>
      <PageHeader title={g.name} description={`${g.institution} · ${g.term} · ${analytics.course_title} · ${analytics.members} студ.`} />

      {analytics.members === 0 ? (
        <EmptyState
          icon={Users}
          title="В потоке пока нет студентов"
          description="Аналитика строится по сдачам студентов потока."
          action={
            <Button variant="outline" asChild>
              <Link href={`/groups/${g.id}`}>К составу потока</Link>
            </Button>
          }
        />
      ) : !started ? (
        <EmptyState
          icon={BarChart3}
          title="Студенты ещё не приступили к задачам"
          description="Как только появятся первые сдачи, здесь будет видно, где поток застревает."
        />
      ) : (
        <GroupAnalyticsPanel analytics={analytics} />
      )}
    </>
  );
}
