import { profileHref } from "@/entities/user/model/href";
import Link from "next/link";
import type { CourseRequest } from "@/entities/course-request";
import { courseRequestStateLabel } from "@/entities/course-request";
import { CourseRequestActions } from "@/features/course-request";
import type { Page } from "@/shared/api";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { Table, TableBody, TableCell, TableRow } from "@/shared/ui/table";

// Таблица заявок вузов страницей (дальше — ?requests_cursor=); блок не
// рендерится, пока заявок нет вовсе.
// nextHref — адрес следующей страницы заявок: его собирает экран, чтобы
// сохранить курсоры соседних списков (потоков) — листание одного списка
// не сбрасывает другой.
export function OpsCourseRequests({ requests: page, nextHref }: { requests: Page<CourseRequest>; nextHref: (cursor: number) => string }) {
  const requests = page.items;
  if (requests.length === 0) return null;
  return (
    <Card>
      <CardHeader className="p-4 pb-2">
        <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Заявки вузов на правку курсов</CardTitle>
      </CardHeader>
      <CardContent className="p-0">
        <Table>
          <TableBody>
            {requests.map((r) => (
              <TableRow key={r.id}>
                <TableCell className="w-24 pl-4 font-mono text-[11.5px]">
                  <span className={r.state === "new" ? "text-state" : r.state === "in_progress" ? "text-brand" : "text-muted-foreground"}>
                    {courseRequestStateLabel[r.state]}
                  </span>
                </TableCell>
                <TableCell>
                  <div className="text-[13.5px]">{r.course_title}</div>
                  <div className="mt-0.5 line-clamp-2 text-[12.5px] text-muted-foreground">{r.body}</div>
                  <div className="mt-1 font-mono text-[11px] text-muted-foreground">
                    {r.group_name} ·{" "}
                    <Link href={profileHref(r.author)} className="hover:text-brand hover:underline">
                      @{r.author}
                    </Link>
                    {r.claimed_by ? ` · взял @${r.claimed_by}` : ""}
                  </div>
                </TableCell>
                <TableCell className="w-32 pr-4 text-right">
                  <CourseRequestActions id={r.id} state={r.state} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {page.next_cursor && (
          <div className="border-t px-4 py-3 text-right">
            <Link href={nextHref(page.next_cursor)} className="text-sm text-brand hover:opacity-80">
              Показать ещё →
            </Link>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

// Новый материал от вуза — самая свежая необработанная заявка; единственный
// ember экрана "Обзор" (см. дизайн-систему, один CTA на экран).
export function NewMaterialCard({ request }: { request?: CourseRequest }) {
  if (!request) return null;
  return (
    <Card>
      <CardContent className="p-4">
        <span className="mb-2.5 block font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-state">новый материал от вуза</span>
        <div className="text-[13.5px]">{request.course_title}</div>
        <p className="mt-1 line-clamp-3 text-[12.5px] leading-snug text-muted-foreground">{request.body}</p>
        <p className="mt-1.5 font-mono text-[11px] text-muted-foreground">
          {request.group_name} ·{" "}
          <Link href={profileHref(request.author)} className="hover:text-brand hover:underline">
            @{request.author}
          </Link>
        </p>
        <Button asChild className="mt-3.5 h-10 w-full">
          <Link href={`/admin/constructor?courseId=${request.course_id}`}>Собрать урок</Link>
        </Button>
      </CardContent>
    </Card>
  );
}
