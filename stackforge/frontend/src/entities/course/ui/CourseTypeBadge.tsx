import { Badge } from "@/shared/ui/badge";
import { courseTypeLabel, type CourseType } from "../model/types";

export function CourseTypeBadge({ type }: { type: CourseType }) {
  return <Badge>{courseTypeLabel[type]}</Badge>;
}
