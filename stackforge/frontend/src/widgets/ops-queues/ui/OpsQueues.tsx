import Link from "next/link";
import { cn } from "cn";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";

export interface OpsQueue {
  href: string;
  label: string;
  count: number;
}

// «Очереди» на обзоре админа: сколько ждёт руки (новые заявки на демо и
// баг-репорты, неоплаченные заказы, заблокированные, почта без подтверждения)
// и ссылка сразу в нужный фильтр. Очередь без данных не рисуется; нет ни
// одной — не рисуется и карточка.
export function OpsQueues({ queues }: { queues: OpsQueue[] }) {
  const open = queues.filter((q) => q.count > 0);
  if (open.length === 0) return null;
  return (
    <Card>
      <CardHeader className="p-4 pb-3">
        <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Очереди</CardTitle>
      </CardHeader>
      <CardContent className="p-0">
        <ul className="divide-y border-t">
          {open.map((q) => (
            <li key={q.href}>
              <Link href={q.href} className="flex items-center justify-between gap-3 px-4 py-2.5 text-[13px] hover:bg-accent">
                <span>{q.label}</span>
                <span className={cn("font-mono text-[14px]", "text-state")}>{q.count}</span>
              </Link>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  );
}
