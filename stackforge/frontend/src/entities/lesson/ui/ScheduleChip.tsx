import { cn } from "cn";
import type { LessonSchedule } from "../model/types";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

const DAY = { day: "numeric", month: "short" } as const;

// ScheduleChip — подсказка по расписанию потока у строки урока: «откроется 15 окт»,
// «срок 20 окт», «срок 20 окт · скоро», «просрочено · срок был 20 окт». Это подсказка,
// не замок: урок открыт всегда. У сданного урока и урока без дат — ничего.
export function ScheduleChip({ schedule, className }: { schedule: LessonSchedule | undefined; className?: string }) {
  if (!schedule || schedule.state === "done") return null;
  const { state, opens_at, due_at } = schedule;
  const urgent = state === "due_soon" || state === "overdue";

  let content: React.ReactNode = null;
  if (state === "upcoming" && opens_at) {
    content = (
      <>
        откроется <LocalDateTime value={opens_at} options={DAY} />
      </>
    );
  } else if (state === "overdue" && due_at) {
    content = (
      <>
        просрочено · срок был <LocalDateTime value={due_at} options={DAY} />
      </>
    );
  } else if (due_at) {
    content = (
      <>
        срок <LocalDateTime value={due_at} options={DAY} />
        {state === "due_soon" && " · скоро"}
      </>
    );
  }
  if (!content) return null;
  return <span className={cn("font-mono text-[11.5px]", urgent ? "text-state" : "text-muted-foreground", className)}>{content}</span>;
}
