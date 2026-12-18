import Link from "next/link";
import { ReceiptText } from "lucide-react";
import { cn } from "cn";
import { formatPrice } from "@/entities/course";
import { ORDER_STATUSES, orderStatusLabel, type AdminOrdersPage, type OrderStatus } from "@/entities/order";
import { OrderActions } from "@/features/manage-order";
import { profileHref } from "@/entities/user";
import { EmptyState } from "@/shared/ui";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Input } from "@/shared/ui/input";
import { Button } from "@/shared/ui/button";
import { plural } from "@/shared/lib";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

const statusTone: Record<OrderStatus, string> = {
  pending: "text-state border-state/40",
  paid: "text-success border-success/40",
  failed: "text-danger border-danger/40",
  canceled: "text-muted-foreground",
};

function href(status: string, q: string, cursor?: number) {
  const p = new URLSearchParams();
  if (status) p.set("status", status);
  if (q) p.set("q", q);
  if (cursor) p.set("cursor", String(cursor));
  const s = p.toString();
  return s ? `/admin/orders?${s}` : "/admin/orders";
}

// Заказы платформенных курсов: сводка по статусам, фильтр, поиск по номеру/нику/почте и
// ручные действия. Порядок и сводку считает сервер.
export function OrdersTable({ orders, status, q }: { orders: AdminOrdersPage; status: OrderStatus | ""; q: string }) {
  const { summary } = orders;
  return (
    <div className="flex flex-col gap-4">
      <dl className="grid grid-cols-2 gap-3 md:grid-cols-4">
        <Stat label="выручка" value={formatPrice(summary.paid.amount_rub)} hint={`${summary.paid.count} ${plural(summary.paid.count, ["оплата", "оплаты", "оплат"])}`} tone="success" />
        <Stat label="ждут оплаты" value={String(summary.pending.count)} hint={formatPrice(summary.pending.amount_rub)} tone={summary.pending.count ? "state" : undefined} />
        <Stat label="отказы" value={String(summary.failed.count)} hint="разобрать вручную" />
        <Stat label="отменены" value={String(summary.canceled.count)} />
      </dl>

      <Card className="min-w-0">
        <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 lg:flex-row lg:items-center lg:justify-between">
          <span className="font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
            {orders.total_count} {plural(orders.total_count, ["заказ", "заказа", "заказов"])}
          </span>
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
            <form action="/admin/orders" className="flex items-center gap-2">
              {status && <input type="hidden" name="status" value={status} />}
              <Input name="q" defaultValue={q} placeholder="№ заказа, ник или почта" aria-label="Поиск заказа" className="h-8 w-56" />
              <Button type="submit" variant="outline" size="sm" className="h-8">
                Найти
              </Button>
            </form>
            <nav aria-label="Фильтр по статусу" className="flex flex-wrap gap-1 rounded-md bg-muted p-[3px]">
              {(["", ...ORDER_STATUSES] as const).map((s) => (
                <Link
                  key={s || "all"}
                  href={href(s, q)}
                  className={cn(
                    "rounded-sm px-3 py-1 font-mono text-[11.5px]",
                    status === s ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {s ? orderStatusLabel[s] : "все"}
                </Link>
              ))}
            </nav>
          </div>
        </CardHeader>
        <CardContent className="p-0">
          {orders.items.length === 0 ? (
            <EmptyState
              icon={ReceiptText}
              title={status || q ? "Таких заказов нет" : "Заказов пока нет"}
              description={status || q ? "Смените фильтр или поисковый запрос." : "Они появятся, когда покупатель нажмёт «Купить» на платном курсе (нужен подключённый платёжный провайдер)."}
              className="border-none"
            />
          ) : (
            <ul className="divide-y border-t">
              {orders.items.map((o) => (
                <li key={o.id} className="flex flex-col gap-3 px-4 py-3.5 lg:flex-row lg:items-center lg:gap-6">
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-mono text-[14px] font-bold">№{o.id}</span>
                      <span className={cn("rounded border px-1.5 py-0.5 font-mono text-[10.5px]", statusTone[o.status])}>{orderStatusLabel[o.status]}</span>
                      <span className="font-mono text-[13px]">{formatPrice(o.amount_rub)}</span>
                    </div>
                    <div className="mt-0.5 truncate text-[13px]">
                      <Link href={`/admin/courses/${o.course_id}`} className="text-brand hover:underline">
                        {o.course_title || `курс ${o.course_id}`}
                      </Link>
                      {" · "}
                      {o.nickname ? (
                        <>
                          <Link href={profileHref(o.nickname)} className="hover:underline">
                            {o.name || `@${o.nickname}`}
                          </Link>
                          <span className="text-muted-foreground"> · {o.email}</span>
                        </>
                      ) : (
                        <span className="text-muted-foreground">аккаунт удалён</span>
                      )}
                    </div>
                    <div className="mt-0.5 font-mono text-[11.5px] text-muted-foreground">
                      {o.provider}
                      {o.provider_ref ? ` · ${o.provider_ref}` : ""} ·{" "}
                      <LocalDateTime value={o.created_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
                      {o.paid_at && (
                        <>
                          {" · оплачен "}
                          <LocalDateTime value={o.paid_at} options={{ day: "numeric", month: "long", hour: "2-digit", minute: "2-digit" }} />
                        </>
                      )}
                    </div>
                  </div>
                  <OrderActions order={o} />
                </li>
              ))}
            </ul>
          )}
          {orders.next_cursor && (
            <div className="border-t px-4 py-3 text-right">
              <Link href={href(status, q, orders.next_cursor)} className="text-sm text-brand hover:opacity-80">
                Показать ещё →
              </Link>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}

function Stat({ label, value, hint, tone }: { label: string; value: string; hint?: string; tone?: "success" | "state" }) {
  return (
    <div className="rounded-md border bg-card px-4 py-3">
      <dt className="font-mono text-[10.5px] uppercase tracking-[0.12em] text-muted-foreground">{label}</dt>
      <dd className={cn("mt-1 font-mono text-[22px] leading-none", tone === "success" && "text-success", tone === "state" && "text-state")}>{value}</dd>
      {hint && <dd className="mt-1.5 text-[12px] text-muted-foreground">{hint}</dd>}
    </div>
  );
}
