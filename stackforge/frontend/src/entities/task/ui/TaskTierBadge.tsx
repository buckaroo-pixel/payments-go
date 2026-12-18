import { Badge } from "@/shared/ui/badge";
import { tierLabel, type Task } from "../model/types";

// TaskTierBadge — тир задачи в таблицах каталога: дан — brand (ступень,
// требующая акцента), кю — нейтральный контур. Без тира не рисуется вовсе.
export function TaskTierBadge({ task }: { task: Pick<Task, "kyu_tier" | "dan_tier"> }) {
  const label = tierLabel(task);
  if (!label) return null;
  return (
    <Badge variant={task.dan_tier != null ? "brand" : "outline"} className="text-[11px]">
      {label}
    </Badge>
  );
}
