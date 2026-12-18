import Link from "next/link";
import { FileText } from "lucide-react";
import { cn } from "cn";
import { requireSession } from "@/shared/session";
import { courseRequestStateLabel, listAdminCourseRequests, type CourseRequestState } from "@/entities/course-request";
import { OpsCourseRequests } from "@/widgets/ops-course-requests";
import { EmptyState, PageContainer } from "@/shared/ui";
import { Card, CardHeader } from "@/shared/ui/card";
import { plural } from "@/shared/lib";

const STATES: CourseRequestState[] = ["new", "in_progress", "closed"];

// «Заявки на правку курсов» (admin): запросы вузов на изменение материалов,
// с фильтром по статусу. Порядок и счётчик — с сервера.
export async function AdminCourseRequestsView({ state, cursor }: { state?: string; cursor?: string }) {
  const session = await requireSession();
  const filter = STATES.includes(state as CourseRequestState) ? (state as CourseRequestState) : "";
  const page = await listAdminCourseRequests(session.accessToken, { state: filter || undefined, cursor });
  const href = (s: string, c?: number) => {
    const q = new URLSearchParams({ ...(s ? { state: s } : {}), ...(c ? { cursor: String(c) } : {}) }).toString();
    return q ? `/admin/course-requests?${q}` : "/admin/course-requests";
  };
  return (
    <PageContainer>
      <div className="flex min-w-0 flex-col gap-4">
        <Card>
          <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
            <span className="font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
              {page.total_count} {plural(page.total_count, ["заявка", "заявки", "заявок"])}
            </span>
            <nav aria-label="Фильтр по статусу" className="flex flex-wrap gap-1 rounded-md bg-muted p-[3px]">
              {(["", ...STATES] as const).map((s) => (
                <Link
                  key={s || "all"}
                  href={href(s)}
                  className={cn(
                    "rounded-sm px-3 py-1 font-mono text-[11.5px]",
                    filter === s ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {s ? courseRequestStateLabel[s] : "все"}
                </Link>
              ))}
            </nav>
          </CardHeader>
        </Card>
        {page.items.length === 0 ? (
          <EmptyState
            icon={FileText}
            title={filter ? "Таких заявок нет" : "Заявок на правку пока нет"}
            description={filter ? "Смените фильтр статуса." : "Они появятся, когда преподаватель вуза попросит изменить материалы курса."}
          />
        ) : (
          <OpsCourseRequests requests={page} nextHref={(c) => href(filter, c)} />
        )}
      </div>
    </PageContainer>
  );
}
