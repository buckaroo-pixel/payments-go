import Link from "next/link";
import { Inbox } from "lucide-react";
import { cn } from "cn";
import { DEMO_REQUEST_STATES, demoRequestStateLabel, type DemoRequest, type DemoRequestState } from "@/entities/demo-request";
import { DemoRequestStateSelect, SendToCRMButton } from "@/features/manage-demo-request";
import type { Page } from "@/shared/api";
import { EmptyState } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

// Заявки на демо с лендинга: кто, откуда, как связаться, что просил, статус.
// Порядок — с сервера (свежие сверху); страница — общая пагинация core-api,
// число в шапке — total_count по фильтру, а не длина страницы.
export function DemoRequestsTable({ requests, state }: { requests: Page<DemoRequest>; state: DemoRequestState | "" }) {
  const nextHref = requests.next_cursor
    ? `/admin/demo-requests?${new URLSearchParams({ ...(state ? { state } : {}), cursor: String(requests.next_cursor) })}`
    : null;
  return (
    <Card className="min-w-0">
      <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
        <span className="font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
          {requests.total_count} {plural(requests.total_count, ["заявка", "заявки", "заявок"])}
        </span>
        <nav aria-label="Фильтр по статусу" className="flex flex-wrap gap-1 rounded-md bg-muted p-[3px]">
          {(["", ...DEMO_REQUEST_STATES] as const).map((s) => (
            <Link
              key={s || "all"}
              href={s ? `/admin/demo-requests?state=${s}` : "/admin/demo-requests"}
              className={cn(
                "rounded-sm px-3 py-1 font-mono text-[11.5px]",
                state === s ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {s ? demoRequestStateLabel[s] : "все"}
            </Link>
          ))}
        </nav>
      </CardHeader>
      <CardContent className="p-0">
        {requests.items.length === 0 ? (
          <EmptyState
            icon={Inbox}
            title={state ? "Таких заявок нет" : "Заявок на демо пока нет"}
            description={state ? "Смените фильтр статуса." : "Они появятся, когда вуз отправит форму «Запросить демо» на лендинге."}
            className="border-none"
          />
        ) : (
          <ul className="divide-y border-t">
            {requests.items.map((r) => (
              <li key={r.id} className="flex flex-col gap-3 px-4 py-3.5 md:flex-row md:items-start md:gap-6">
                <div className="min-w-0 flex-1">
                  <div className="font-mono text-[14px] font-bold">{r.institution}</div>
                  <div className="mt-0.5 text-[13px]">
                    {r.contact_name} ·{" "}
                    <a href={`mailto:${r.email}`} className="text-brand hover:underline">
                      {r.email}
                    </a>
                    {r.phone && <span className="text-muted-foreground"> · {r.phone}</span>}
                  </div>
                  {r.comment && <p className="mt-1.5 whitespace-pre-wrap text-[13px] text-muted-foreground">{r.comment}</p>}
                  <CRMStatus request={r} />
                </div>
                <div className="flex shrink-0 items-center gap-4">
                  <Eyebrow className="whitespace-nowrap">
                    <LocalDateTime value={r.created_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
                  </Eyebrow>
                  <DemoRequestStateSelect id={r.id} state={r.state} />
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

// Состояние заявки в CRM: сделка создана, последняя ошибка отправки или
// «не отправлена» с кнопкой ручной отправки.
function CRMStatus({ request: r }: { request: DemoRequest }) {
  if (r.in_crm) {
    return (
      <div className="mt-2 font-mono text-[11.5px] text-success">
        в CRM · сделка {r.crm_deal_id}
        {r.crm_sent_at && (
          <>
            {" · "}
            <LocalDateTime value={r.crm_sent_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
          </>
        )}
      </div>
    );
  }
  return (
    <div className="mt-2 flex flex-wrap items-center gap-3">
      <span className={cn("font-mono text-[11.5px]", r.crm_error ? "text-destructive" : "text-muted-foreground")}>
        {r.crm_error ? `CRM: ${r.crm_error}` : "в CRM не отправлена"}
      </span>
      <SendToCRMButton id={r.id} />
    </div>
  );
}
