import { cn } from "cn";
import { Badge } from "@/shared/ui/badge";
import { courseStateLabel, type CourseState } from "../model/types";

export function CourseStateBadge({ state }: { state: CourseState }) {
  return (
    <Badge
      variant="outline"
      className={cn(
        "whitespace-nowrap font-mono text-[11px] font-normal",
        state === "live" && "border-success text-success",
        state === "draft" && "border-state text-state",
        state === "archived" && "text-muted-foreground",
      )}
    >
      {courseStateLabel[state]}
    </Badge>
  );
}
