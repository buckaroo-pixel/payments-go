import { profileHref } from "@/entities/user/model/href";
import Link from "next/link";
import type { CourseRequest } from "@/entities/course-request";
import { courseRequestStateLabel } from "@/entities/course-request";
import { CreateCourseRequestDialog } from "@/features/course-request";
import type { Page } from "@/shared/api";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

// Заявки вуза на правку курса — своя карточка на экране потока. Кнопка
// подачи есть всегда, поэтому карточка не пустая заглушка даже без заявок.
// Заявки — страницей (размер задаёт экран), дальше — ?requests_cursor=.
export function GroupCourseRequests({ groupId, requests: page }: { groupId: number; requests: Page<CourseRequest> }) {
  const requests = page.items;
  return (
    <Card>
      <CardContent className="p-4">
        <Eyebrow className="mb-2.5">заявка на правку курса</Eyebrow>
        {requests.length === 0 ? (
          <p className="text-[13px] leading-relaxed text-muted-foreground">Заявок по этому потоку пока не было.</p>
        ) : (
          <ul className="divide-y">
            {requests.map((r) => (
              <li key={r.id} className="py-2.5 first:pt-0">
                <div className="flex items-center justify-between gap-2 font-mono text-[11.5px] text-muted-foreground">
                  <span className={r.state === "new" ? "text-state" : r.state === "in_progress" ? "text-brand" : ""}>
                    {courseRequestStateLabel[r.state]}
                  </span>
                  <LocalDateTime value={r.created_at} options={{ day: "numeric", month: "short" }} />
                </div>
                <p className="mt-1 line-clamp-2 text-[13px] leading-snug">{r.body}</p>
                {r.claimed_by && <p className="mt-1 font-mono text-[11px] text-muted-foreground">взял{" "}<Link href={profileHref(r.claimed_by)} className="hover:text-brand hover:underline">@{r.claimed_by}</Link></p>}
              </li>
            ))}
          </ul>
        )}
        {page.next_cursor && (
          <div className="mt-2 text-right">
            <Link href={`/groups/${groupId}?requests_cursor=${page.next_cursor}`} className="text-sm text-brand hover:opacity-80">
              Показать ещё →
            </Link>
          </div>
        )}
        <div className="mt-3">
          <CreateCourseRequestDialog groupId={groupId} />
        </div>
      </CardContent>
    </Card>
  );
}
