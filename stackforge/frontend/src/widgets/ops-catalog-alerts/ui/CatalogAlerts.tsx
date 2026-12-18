import Link from "next/link";
import { AlertTriangle, ArrowRight, Check } from "lucide-react";
import type { OpsCatalogAlert } from "@/entities/ops";
import { Button } from "@/shared/ui/button";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";

// no_checker — задачу нельзя выдать студенту вовсе (см. backend,
// computeCatalogAlerts) — тревожнее, чем low_success_rate, где задача хотя
// бы работает, просто подозрительна. Список ограничен сервером (сводка, не
// реестр) — total говорит, сколько тревог всего; остаток — одной строкой.
export function CatalogAlerts({ alerts, total }: { alerts: OpsCatalogAlert[]; total: number }) {
  const rest = total - alerts.length;
  return (
    <Card className="min-w-0">
      <CardHeader className="px-4 py-3">
        <Eyebrow>каталог требует внимания</Eyebrow>
      </CardHeader>
      <CardContent className="space-y-px p-0 pb-1">
        {alerts.length === 0 ? (
          <p className="flex items-center gap-2 px-4 py-3 text-[13.5px] text-muted-foreground">
            <Check className="size-4 shrink-0 text-success" />
            Каталог в порядке — критических задач нет.
          </p>
        ) : (
          alerts.map((a) => (
            <div key={a.task_id} className="flex items-start gap-3 border-t px-4 py-3">
              <AlertTriangle
                className={`mt-0.5 size-4 shrink-0 ${a.kind === "no_checker" ? "text-state" : "text-muted-foreground"}`}
              />
              <div className="min-w-0 flex-1">
                <div className="text-[13.5px]">{a.title}</div>
                <div className="mt-1 font-mono text-[11.5px] leading-relaxed text-muted-foreground">{a.detail}</div>
              </div>
              <Button asChild variant="outline" size="sm" className="h-8 shrink-0 gap-1.5 font-mono text-[11.5px]">
                <Link href={`/admin/tasks/${a.task_id}`}>
                  разобрать
                  <ArrowRight className="size-3.5" />
                </Link>
              </Button>
            </div>
          ))
        )}
        {rest > 0 && (
          <p className="border-t px-4 py-3 font-mono text-[11.5px] text-muted-foreground">
            и ещё {rest} {plural(rest, ["задача", "задачи", "задач"])} — здесь первые {alerts.length}
          </p>
        )}
      </CardContent>
    </Card>
  );
}
