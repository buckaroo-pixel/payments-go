"use client";

import { useState } from "react";
import { toast } from "sonner";
import { Check } from "lucide-react";
import type { Task } from "@/entities/task";
import type { Submission } from "@/entities/submission";
import { GradeActions } from "@/features/grade-submission";
import { TestResultsPanel } from "@/widgets/task-work";
import { CodePane, Eyebrow } from "@/shared/ui/kit";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

export interface ReviewItem {
  submission: Submission;
  studentName: string;
  attemptNumber: number;
  attemptsTotal: number;
}

/**
 * Экран проверки одной работы — не таблица всех сабмитов сразу (см.
 * CLAUDE.md, "Шаг 4.1"): учитель разбирает очередь по одной, после
 * "Зачесть"/"Отклонить" сразу открывается следующая — отдельной кнопки
 * "дальше" не нужно. items[0] — всегда текущая работа; после оценки просто
 * убираем её из списка (сервер уже пересчитал статус, назад не вернёмся —
 * это ожидаемо, "разобрал и пошёл дальше", не редактируемый черновик).
 */
export function SubmissionReview({ task, items: initialItems }: { task: Task; items: ReviewItem[] }) {
  const [items, setItems] = useState(initialItems);
  const current = items[0];

  function handleGraded(passed: boolean) {
    toast.success(passed ? "Зачтено" : "Отклонено");
    setItems((prev) => prev.slice(1));
  }

  if (!current) {
    return (
      <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-border px-6 py-16 text-center">
        <Check className="size-8 text-success" strokeWidth={1.5} />
        <div className="flex flex-col gap-1">
          <p className="text-sm font-medium text-foreground">Очередь разобрана</p>
          <p className="text-sm text-muted-foreground">Новых работ на проверку по «{task.title}» пока нет.</p>
        </div>
      </div>
    );
  }

  const { submission, studentName, attemptNumber, attemptsTotal } = current;
  const workTitle = submission.code !== undefined ? "Код" : "Вывод песочницы";
  const workContent = submission.code ?? submission.output ?? "";
  const canGrade = submission.status === "manual_review";

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Eyebrow tone="brand" className="inline">
          @{studentName}
        </Eyebrow>
        <h1 className="font-mono text-[19px] font-bold tracking-tight">{task.title}</h1>
        <span className="ml-auto font-mono text-[11px] text-muted-foreground">
          попытка {attemptNumber} из {attemptsTotal} ·{" "}
          <LocalDateTime value={submission.created_at} />
        </span>
      </div>

      <div className="flex min-h-0 flex-1 flex-col gap-4 xl:flex-row">
        <CodePane title={workTitle} className="min-h-[320px] flex-1 xl:min-h-0">
          {workContent || "Пусто"}
        </CodePane>

        <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[380px]">
          <details className="rounded-md border p-3.5">
            <summary className="cursor-pointer text-[13px] font-medium">Условие задачи</summary>
            <p className="mt-2.5 whitespace-pre-wrap text-[13px] leading-relaxed text-muted-foreground">
              {task.description}
            </p>
          </details>

          <TestResultsPanel submission={submission} pending={false} />

          {canGrade && <GradeActions submissionId={submission.id} onGraded={handleGraded} />}
        </div>
      </div>
    </div>
  );
}
