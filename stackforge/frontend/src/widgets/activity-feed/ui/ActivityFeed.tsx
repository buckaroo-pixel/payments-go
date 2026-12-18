import { activityTone, activityWhen, activityTime, type ActivityEntry } from "@/entities/activity";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";

// "Последнее в додзё" — те же четыре вида событий, что и в CLAUDE.md (Волна 2,
// Блок 5): сдача зачтена/дуэль сыграна/урок закрыт/ранг вырос. Вызывающая
// сторона не рендерит карточку вовсе, если items пуст (см. CLAUDE.md,
// "Заглушек нет" — составные экраны не показывают блок без данных).
// title — заголовок карточки: на Главной своё, на профиле — «Недавно».
// actions — справа в шапке (сброс фильтра дня); emptyText — подпись при пустом
// списке (без него пустой список просто не рисует строк); timeOnly — в строке
// только время (лента одного дня).
export function ActivityFeed({
  items,
  title = "Последнее в додзё",
  actions,
  emptyText,
  timeOnly,
}: {
  items: ActivityEntry[];
  title?: React.ReactNode;
  actions?: React.ReactNode;
  emptyText?: string;
  timeOnly?: boolean;
}) {
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-3 p-5 pb-2">
        <CardTitle className="font-mono text-[16px] tracking-tight font-bold">{title}</CardTitle>
        {actions}
      </CardHeader>
      <CardContent className="p-5 pt-0">
        {items.length === 0 && emptyText && (
          <p className="border-t pt-3 text-[13.5px] text-muted-foreground">{emptyText}</p>
        )}
        {items.map((a) => (
          <div key={a.id} className="flex items-center gap-3 border-t py-2.5">
            <span className={"size-1.5 shrink-0 " + (activityTone[a.kind] === "brand" ? "bg-brand" : "bg-state")} />
            <span className="w-28 shrink-0 font-mono text-[11.5px] text-muted-foreground">{timeOnly ? activityTime(a.occurred_at) : activityWhen(a.occurred_at)}</span>
            <span className="min-w-0 flex-1 truncate text-[13.5px]">{a.title}</span>
            <span className="w-16 shrink-0 text-right font-mono text-[12px] text-muted-foreground">{a.gain}</span>
          </div>
        ))}
      </CardContent>
    </Card>
  );
}
