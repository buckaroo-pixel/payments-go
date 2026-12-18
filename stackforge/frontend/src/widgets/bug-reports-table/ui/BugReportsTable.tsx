import Link from "next/link";
import { Bug } from "lucide-react";
import { cn } from "cn";
import { BUG_REPORT_STATES, bugReportStateLabel, type BugReport, type BugReportState } from "@/entities/bug-report";
import { BugReportStateButton } from "@/features/manage-bug-report";
import type { Page } from "@/shared/api";
import { EmptyState } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

// Баг-репорты пользователей: кто, где (страница), в каком браузере, что
// случилось. Порядок и счётчик — с сервера (свежие сверху, total_count по фильтру).
export function BugReportsTable({ reports, state }: { reports: Page<BugReport>; state: BugReportState | "" }) {
  const nextHref = reports.next_cursor
    ? `/admin/bug-reports?${new URLSearchParams({ ...(state ? { state } : {}), cursor: String(reports.next_cursor) })}`
    : null;
  return (
    <Card className="min-w-0">
      <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
        <span className="font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
          {reports.total_count} {plural(reports.total_count, ["репорт", "репорта", "репортов"])}
        </span>
        <nav aria-label="Фильтр по статусу" className="flex flex-wrap gap-1 rounded-md bg-muted p-[3px]">
          {(["", ...BUG_REPORT_STATES] as const).map((s) => (
            <Link
              key={s || "all"}
              href={s ? `/admin/bug-reports?state=${s}` : "/admin/bug-reports"}
              className={cn(
                "rounded-sm px-3 py-1 font-mono text-[11.5px]",
                state === s ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {s ? bugReportStateLabel[s] : "все"}
            </Link>
          ))}
        </nav>
      </CardHeader>
      <CardContent className="p-0">
        {reports.items.length === 0 ? (
          <EmptyState
            icon={Bug}
            title={state ? "Таких репортов нет" : "Баг-репортов пока нет"}
            description={state ? "Смените фильтр статуса." : "Они появятся, когда пользователь нажмёт «Сообщить об ошибке»."}
            className="border-none"
          />
        ) : (
          <ul className="divide-y border-t">
            {reports.items.map((r) => (
              <li key={r.id} className="flex flex-col gap-3 px-4 py-3.5 md:flex-row md:items-start md:gap-6">
                <div className="min-w-0 flex-1">
                  <p className="whitespace-pre-wrap break-words text-[14px]">{r.body}</p>
                  <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11.5px] text-muted-foreground">
                    <span>{r.nickname ? `@${r.nickname}` : "аккаунт удалён"}</span>
                    {r.email && <span>{r.email}</span>}
                    {r.page_path && <span className="text-brand">{r.page_path}</span>}
                  </div>
                  {r.user_agent && <div className="mt-1 break-words font-mono text-[11px] text-muted-foreground/80">{r.user_agent}</div>}
                </div>
                <div className="flex shrink-0 items-center gap-4">
                  <Eyebrow className="whitespace-nowrap">
                    <LocalDateTime value={r.created_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
                  </Eyebrow>
                  <BugReportStateButton id={r.id} state={r.state} />
                </div>
              </li>
            ))}
          </ul>
        )}
        {nextHref && (
          <div className="border-t px-4 py-3 text-right">
            <Link href={nextHref} className="text-sm text-brand hover:opacity-80">
              Показать ещё →
            </Link>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
