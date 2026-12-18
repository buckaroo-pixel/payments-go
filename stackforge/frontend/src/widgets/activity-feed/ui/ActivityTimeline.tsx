import { activityTone, type ActivityEntry } from "@/entities/activity";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

const dayHeading = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

// Лента активности «как история коммитов»: события сгруппированы по дням
// (день — по UTC, как клетки календаря), у каждого дня — заголовок на
// вертикальной линии и список строк со временем. emptyText — подпись при
// пустом списке (день без событий); actions — в правом верхнем углу блока (сброс дня).
export function ActivityTimeline({
  items,
  title,
  actions,
  emptyText,
}: {
  items: ActivityEntry[];
  title: React.ReactNode;
  actions?: React.ReactNode;
  emptyText?: string;
}) {
  const groups: { day: string; items: ActivityEntry[] }[] = [];
  for (const entry of items) {
    const day = entry.occurred_at.slice(0, 10);
    const last = groups[groups.length - 1];
    if (last?.day === day) last.items.push(entry);
    else groups.push({ day, items: [entry] });
  }

  return (
    <Card className="relative">
      <CardHeader className="flex-row items-start justify-between gap-3 p-5 pb-3">
        <CardTitle className="font-mono text-[16px] font-bold tracking-tight">{title}</CardTitle>
        {/* Действия — в правом верхнем углу блока. */}
        {actions && <div className="absolute right-3 top-3">{actions}</div>}
      </CardHeader>
      <CardContent className="p-5 pt-0">
        {groups.length === 0 && emptyText && <p className="border-t pt-3 text-[13.5px] text-muted-foreground">{emptyText}</p>}
        {groups.map((g) => (
          <section key={g.day} className="group relative pb-5 pl-6 last:pb-0">
            {/* Линия и узел дня, как в списке коммитов. */}
            <span aria-hidden className="absolute bottom-0 left-[5px] top-3 w-px bg-border group-last:hidden" />
            <span aria-hidden className="absolute left-0 top-1.5 size-[11px] rounded-full border-2 border-brand bg-card" />
            <h3 className="font-mono text-[12.5px] text-muted-foreground">{dayHeading.format(new Date(`${g.day}T00:00:00Z`))}</h3>
            <ul className="mt-2 divide-y overflow-hidden rounded-md border">
              {g.items.map((a) => (
                <li key={a.id} className="flex items-center gap-3 bg-card px-3 py-2.5">
                  <span aria-hidden className={"size-1.5 shrink-0 rounded-full " + (activityTone[a.kind] === "brand" ? "bg-brand" : "bg-state")} />
                  <span className="min-w-0 flex-1 truncate text-[13.5px]">{a.title}</span>
                  {a.gain && <span className="shrink-0 font-mono text-[12px] text-muted-foreground">{a.gain}</span>}
                  <LocalDateTime
                    value={a.occurred_at}
                    options={{ hour: "2-digit", minute: "2-digit" }}
                    className="w-11 shrink-0 text-right font-mono text-[11.5px] text-muted-foreground"
                  />
                </li>
              ))}
            </ul>
          </section>
        ))}
      </CardContent>
    </Card>
  );
}
