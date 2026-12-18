import { profileHref } from "@/entities/user/model/href";
import Link from "next/link";
import { ArrowRight, Check, Clock } from "lucide-react";
import type { PendingGroupSubmission } from "@/entities/group";
import { relativeTime } from "@/entities/group";
import type { Page } from "@/shared/api";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";

// Очередь уже отсортирована бэкендом по времени отправки (старые — первыми,
// см. groups, ReviewQueue → submissions.ListPendingReview) — "Проверить
// сабмиты" ведёт на самый старый сабмит: экран проверки задачи уже есть
// (/courses/{id}/tasks/{taskId}/submissions, features/grade-submission) —
// отдельного одиночного диалога на один сабмит не строим, это была бы та же
// функциональность вторым способом.
//
// Очередь приходит страницей: бейдж — total_count всей очереди потока, а
// не длина страницы; дальше — «Показать ещё» через ?queue_cursor=.
export function ReviewQueue({
  groupId,
  courseId,
  queue: page,
  nicknameByUserId,
}: {
  groupId: number;
  courseId: number;
  queue: Page<PendingGroupSubmission>;
  // Ник — из уже загруженного ростера (все участники очереди — члены
  // потока, см. groups.ReviewQueue), отдельного джойна на бэкенде для
  // этого одного поля заводить не стали.
  nicknameByUserId: Map<number, string>;
}) {
  const queue = page.items;
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between space-y-0 p-4 pb-2">
        <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Ручная проверка</CardTitle>
        {page.total_count > 0 && (
          <Badge variant="outline" className="whitespace-nowrap border-state font-mono text-[11px] font-normal text-state">
            {page.total_count} в очереди
          </Badge>
        )}
      </CardHeader>
      <CardContent className="p-4 pt-0">
        {queue.length === 0 ? (
          <p className="flex items-center gap-2 py-3 text-[13px] text-muted-foreground">
            <Check className="size-4 shrink-0 text-success" />
            Очередь пуста — все сабмиты проверены.
          </p>
        ) : (
          <>
            {queue.map((q) => (
              <div key={q.submission_id} className="border-t py-3">
                <div className="flex items-center gap-2.5">
                  {nicknameByUserId.get(q.user_id) ? (
                    <Link href={profileHref(nicknameByUserId.get(q.user_id)!)} className="font-mono text-[12.5px] hover:text-brand hover:underline">
                      @{nicknameByUserId.get(q.user_id)}
                    </Link>
                  ) : (
                    <span className="font-mono text-[12.5px]">#{q.user_id}</span>
                  )}
                  <span className="ml-auto flex items-center gap-1.5 font-mono text-[11px] text-muted-foreground">
                    <Clock className="size-3" />
                    {relativeTime(q.submitted_at)}
                  </span>
                </div>
                <div className="mt-1.5 text-[12.5px] text-muted-foreground">{q.task_title}</div>
              </div>
            ))}
            {page.next_cursor && (
              <div className="border-t pt-3 text-right">
                <Link href={`/groups/${groupId}?queue_cursor=${page.next_cursor}`} className="text-sm text-brand hover:opacity-80">
                  Показать ещё →
                </Link>
              </div>
            )}
            <Button asChild className="mt-4 h-11 w-full gap-2">
              <Link href={`/courses/${courseId}/tasks/${queue[0].task_id}/submissions`}>
                Проверить сабмиты
                <ArrowRight className="size-4" />
              </Link>
            </Button>
          </>
        )}
      </CardContent>
    </Card>
  );
}
