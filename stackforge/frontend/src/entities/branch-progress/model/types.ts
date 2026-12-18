import type { TaskType } from "@/entities/task";

// BranchProgress — GET /me/branch-progress (backend/core-api/internal/platform/
// httpserver/httpserver.go, handleBranchProgress). НЕ ранг ветки — ранг один
// на всю платформу (см. CLAUDE.md, "Ранги и ветки"). Solved/available — уже
// только среди задач "твоего уровня" (см. shared/lib/rank), не вообще все
// задачи ветки.
export interface BranchProgress {
  branch: TaskType;
  solved: number;
  available: number;
  progress_pct: number;
}
