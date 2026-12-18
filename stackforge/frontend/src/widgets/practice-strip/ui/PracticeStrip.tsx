import { cn } from "cn";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/shared/ui/card";

// 14 дней, старые слева — те же дни, что отдаёт /me/activity/practice-strip
// (activityquery.PracticeDays, см. backend). Пропуск дня — не ошибка и не
// "нет данных", а обычное состояние клетки (см. CLAUDE.md — календарная
// полоса рисует все 14 слотов всегда, пустая клетка сама по себе честный
// ответ "в этот день практики не было").
export function PracticeStrip({ days }: { days: boolean[] }) {
  const activeCount = days.filter(Boolean).length;
  return (
    <Card>
      <CardHeader className="space-y-1 p-4 pb-3">
        <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Практика</CardTitle>
        <CardDescription className="text-[12.5px] leading-snug">
          {activeCount} из {days.length} дней за две недели
        </CardDescription>
      </CardHeader>
      <CardContent className="p-4 pt-0">
        <div className="flex gap-1">
          {days.map((active, i) => (
            <span key={i} className={cn("h-4 flex-1 rounded-sm", active ? "bg-brand" : "bg-muted")} />
          ))}
        </div>
      </CardContent>
    </Card>
  );
}
