"use client";

import { useSearchParams } from "next/navigation";
import { LessonSkeleton } from "@/shared/ui/page-skeletons";

// Урок — полоса шагов и шаг из адреса (?step=): колонка теории или рабочее
// место задачи. Client — ради useSearchParams: loading.tsx параметров
// запроса не получает.
export default function Loading() {
  const step = useSearchParams().get("step") === "task" ? "task" : "theory";
  return <LessonSkeleton step={step} />;
}
