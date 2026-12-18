import Link from "next/link";
import { ScrollText } from "lucide-react";
import { cn } from "cn";
import { AUDIT_SECTIONS, auditSectionLabel, type AuditEntry, type AuditSection } from "@/entities/audit-log";
import { profileHref } from "@/entities/user/model/href";
import type { Page } from "@/shared/api";
import { EmptyState } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

// Куда ведёт цель действия: id в адресе — только у пользователя и курса,
// у остальных экран один (заказы ищем по номеру).
function targetHref(e: AuditEntry): string | null {
  switch (e.target_kind) {
    case "users":
      return e.target_id ? `/admin/users/${e.target_id}` : null;
    case "courses":
      return e.target_id ? `/admin/courses/${e.target_id}` : null;
    case "orders":
      return e.target_id ? `/admin/orders?q=${e.target_id}` : null;
    case "demo-requests":
    case "bug-reports":
    case "course-requests":
      return `/admin/${e.target_kind}`;
    default:
      return null;
  }
}

const targetNoun: Record<string, string> = {
  users: "пользователь",
  courses: "курс",
  orders: "заказ",
  "demo-requests": "заявка",
  "bug-reports": "репорт",
  "course-requests": "заявка",
};

// Параметры действия одной строкой: «роль: teacher · причина: спам».
function detailsLine(d: AuditEntry["details"]): string {
  const parts: string[] = [];
  if (d.role) parts.push(`роль: ${d.role}`);
  if (d.state) parts.push(`статус: ${d.state}`);
  if (d.login) parts.push(`кого: ${d.login}`);
  if (d.logins_count) parts.push(`${d.logins_count} ${plural(Number(d.logins_count), ["человек", "человека", "человек"])}`);
  if (d.course_id) parts.push(`курс №${d.course_id}`);
  if (d.reason) parts.push(`причина: ${d.reason}`);
  if (d.send_email) parts.push("с письмом");
  return parts.join(" · ");
}

// Журнал действий администраторов: кто, что, над чем и когда. Порядок и
// счётчик — с сервера (свежие сверху, total_count по фильтру).
export function AuditLogTable({ log, section }: { log: Page<AuditEntry>; section: AuditSection | "" }) {
  const nextHref = log.next_cursor
    ? `/admin/audit-log?${new URLSearchParams({ ...(section ? { section } : {}), cursor: String(log.next_cursor) })}`
    : null;
  return (
    <Card className="min-w-0">
      <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 lg:flex-row lg:items-center lg:justify-between">
        <span className="font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
          {log.total_count} {plural(log.total_count, ["действие", "действия", "действий"])}
        </span>
        <nav aria-label="Фильтр по разделу" className="flex flex-wrap gap-1 rounded-md bg-muted p-[3px]">
          {(["", ...AUDIT_SECTIONS] as const).map((s) => (
            <Link
              key={s || "all"}
              href={s ? `/admin/audit-log?section=${s}` : "/admin/audit-log"}
              className={cn(
                "rounded-sm px-3 py-1 font-mono text-[11.5px]",
                section === s ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {s ? auditSectionLabel[s] : "все"}
            </Link>
          ))}
        </nav>
      </CardHeader>
      <CardContent className="p-0">
        {log.items.length === 0 ? (
          <EmptyState
            icon={ScrollText}
            title={section ? "В этом разделе действий нет" : "Журнал пока пуст"}
            description={section ? "Смените раздел." : "Сюда попадают блокировки, смена ролей, ручные оплаты и другие изменения администраторов."}
            className="border-none"
          />
        ) : (
          <ul className="divide-y border-t">
            {log.items.map((e) => {
              const href = targetHref(e);
              const extra = detailsLine(e.details);
              return (
                <li key={e.id} className="flex flex-col gap-1.5 px-4 py-3 md:flex-row md:items-start md:gap-6">
                  <div className="min-w-0 flex-1">
                    <p className="text-[14px]">{e.action}</p>
                    <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11.5px] text-muted-foreground">
                      {e.actor_nickname ? (
                        <Link href={profileHref(e.actor_nickname)} className="hover:text-brand hover:underline">
                          @{e.actor_nickname}
                        </Link>
                      ) : (
                        <span>аккаунт удалён</span>
                      )}
                      {href && e.target_id !== null && (
                        <Link href={href} className="text-brand hover:underline">
                          {targetNoun[e.target_kind] ?? "объект"} №{e.target_id}
                        </Link>
                      )}
                      {extra && <span>{extra}</span>}
                    </div>
                  </div>
                  <Eyebrow className="whitespace-nowrap">
                    <LocalDateTime value={e.created_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
                  </Eyebrow>
                </li>
              );
            })}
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
