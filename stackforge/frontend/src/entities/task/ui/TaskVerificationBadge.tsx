import { cn } from "cn";
import { Badge } from "@/shared/ui/badge";
import type { Task } from "../model/types";

// TaskVerificationBadge — видна ли задача студентам (см. CLAUDE.md, "Волна 2":
// автопроверка скрыта, пока не сошлись три контрольных прогона). Задаче с
// ручной проверкой гейт не нужен — у неё своя, нейтральная пометка.
export function TaskVerificationBadge({ task }: { task: Pick<Task, "verified" | "requires_verification"> }) {
  const label = !task.requires_verification ? "ручная проверка" : task.verified ? "проверена" : "не проверена";
  return (
    <Badge
      variant="outline"
      className={cn(
        "text-[11px]",
        !task.requires_verification && "text-muted-foreground",
        task.requires_verification && task.verified && "border-success text-success",
        task.requires_verification && !task.verified && "border-state text-state",
      )}
    >
      {label}
    </Badge>
  );
}
