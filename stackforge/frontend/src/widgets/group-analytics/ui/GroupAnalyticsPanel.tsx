import Link from "next/link";
import { cn } from "cn";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";
import type { GroupAnalytics } from "@/entities/group";
import { Card, CardContent } from "@/shared/ui/card";
import { Progress } from "@/shared/ui/progress";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";

type TaskStat = GroupAnalytics["tasks"][number];

// formatDuration — медиана времени до зачёта: «8 мин», «2 ч 5 мин», «3 дн».
function formatDuration(seconds: number): string {
  const m = Math.round(seconds / 60);
  if (m < 1) return "< 1 мин";
  if (m < 60) return `${m} мин`;
  const h = Math.floor(m / 60);
  if (h < 48) return m % 60 ? `${h} ч ${m % 60} мин` : `${h} ч`;
  return `${Math.round(h / 24)} дн`;
}

function formatAttempts(n?: number): string {
  if (n === undefined) return "—";
  return Number.isInteger(n) ? String(n) : n.toFixed(1).replace(".", ",");
}

function students(n: number) {
  return `${n} ${plural(n, ["студент", "студента", "студентов"])}`;
}

// GroupAnalyticsPanel — аналитика потока по курсу: где застревают (начали,
// но не сдали), воронка уроков (сколько закрыли каждый) и сводка по каждой
// задаче. Все числа и порядок «где застревают» — с сервера.
export function GroupAnalyticsPanel({ analytics }: { analytics: GroupAnalytics }) {
  const byId = new Map(analytics.tasks.map((t) => [t.task_id, t]));
  const hardest = analytics.hardest.map((id) => byId.get(id)).filter((t): t is TaskStat => !!t);
  const courseId = analytics.group.course_id;

  return (
    <div className="flex flex-col gap-4">
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        {hardest.length > 0 && (
          <Card>
            <CardContent className="p-5">
              <Eyebrow tone="state" className="mb-1">
                где застревают
              </Eyebrow>
              <p className="mb-4 text-[13px] text-muted-foreground">Начали, но так и не сдали — ни одна попытка не зачтена и не ждёт проверки.</p>
              <ol className="flex flex-col divide-y">
                {hardest.map((t) => (
                  <li key={t.task_id} className="flex items-center gap-3 py-2.5">
                    <div className="min-w-0 flex-1">
                      <Link href={`/courses/${courseId}/tasks/${t.task_id}/submissions`} className="block truncate text-[14px] hover:text-brand">
                        {t.title}
                      </Link>
                      <p className="truncate font-mono text-[11.5px] text-muted-foreground">{t.lesson_title}</p>
                    </div>
                    <div className="shrink-0 text-right">
                      <div className="font-mono text-[14px] text-state">{students(t.stuck)}</div>
                      <div className="font-mono text-[11px] text-muted-foreground">решили {t.solved}</div>
                    </div>
                  </li>
                ))}
              </ol>
            </CardContent>
          </Card>
        )}

        {analytics.lessons.length > 0 && (
          <Card>
            <CardContent className="p-5">
              <Eyebrow className="mb-1">воронка уроков</Eyebrow>
              <p className="mb-4 text-[13px] text-muted-foreground">Сколько студентов сдали все задачи урока.</p>
              <ol className="flex flex-col gap-3">
                {analytics.lessons.map((l, i) => (
                  <li key={l.lesson_id}>
                    <div className="mb-1.5 flex justify-between gap-3 text-[13px]">
                      <span className="truncate">
                        <span className="font-mono text-muted-foreground">{i + 1}.</span> {l.title}
                      </span>
                      <span className="shrink-0 font-mono">
                        {l.completed}
                        <span className="text-muted-foreground">/{analytics.members}</span>
                      </span>
                    </div>
                    <Progress value={l.completed_pct} className="h-1.5" />
                    {l.due_at && (
                      <p className={cn("mt-1 font-mono text-[11.5px]", l.overdue ? "text-state" : "text-muted-foreground")}>
                        срок <LocalDateTime value={l.due_at} options={{ day: "numeric", month: "long" }} />
                        {l.overdue ? ` · не закрыли к сроку: ${l.overdue}` : ""}
                      </p>
                    )}
                  </li>
                ))}
              </ol>
            </CardContent>
          </Card>
        )}
      </div>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[720px] text-[13px]">
            <thead>
              <tr className="border-b text-left">
                {["задача", "сдали", "начали", "застряли", "на проверке", "попыток до зачёта", "время до зачёта"].map((h, i) => (
                  <th key={h} className={cn("px-4 py-2.5 font-mono text-[10.5px] font-bold tracking-[0.12em] text-muted-foreground uppercase", i > 0 && "text-right")}>
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y">
              {analytics.tasks.map((t) => (
                <tr key={t.task_id}>
                  <td className="px-4 py-2.5">
                    <Link href={`/courses/${courseId}/tasks/${t.task_id}/submissions`} className="hover:text-brand">
                      {t.title}
                    </Link>
                    <div className="font-mono text-[11px] text-muted-foreground">{t.lesson_title}</div>
                  </td>
                  <td className="px-4 py-2.5">
                    <div className="ml-auto flex w-36 items-center gap-2">
                      <Progress value={t.solved_pct} className="h-1.5" />
                      <span className="w-10 shrink-0 text-right font-mono">{t.solved_pct}%</span>
                    </div>
                  </td>
                  <td className="px-4 py-2.5 text-right font-mono">{t.attempted}</td>
                  <td className={cn("px-4 py-2.5 text-right font-mono", t.stuck > 0 && "text-state")}>{t.stuck}</td>
                  <td className="px-4 py-2.5 text-right font-mono">{t.in_review}</td>
                  <td className="px-4 py-2.5 text-right font-mono">{formatAttempts(t.median_attempts)}</td>
                  <td className="px-4 py-2.5 text-right font-mono">
                    {t.median_solve_seconds !== undefined ? formatDuration(t.median_solve_seconds) : "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="border-t px-4 py-2.5 text-[12px] text-muted-foreground">
          Медианы — по студентам, которые задачу сдали; время — от первой попытки до зачёта.
        </p>
      </Card>
    </div>
  );
}
