"use client";

import { ArrowLeft, Check, Clock, History, Undo2, X } from "lucide-react";
import type { Submission } from "@/entities/submission";
import { submissionStatusLabel } from "@/entities/submission/model/types";
import { TestResultsPanel } from "@/widgets/task-work";
import { cn } from "cn";
import { EmptyState } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { CodePane, Eyebrow } from "@/shared/ui/kit";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

/**
 * «Попытки» — свои сдачи по задаче, от новых к старым, включая пробные
 * запуски (помечены). Клик по попытке открывает её код (только чтение) и
 * результаты; «Восстановить в редактор» кладёт код и язык попытки в
 * редактор (только code_judge — у песочницы кода нет; у урока — только
 * попытки на языке задачи).
 */
export function AttemptsTab({
  attempts,
  total,
  selectedId,
  onSelect,
  onRestore,
  languageNames,
  canRestore,
}: {
  attempts: Submission[];
  total: number;
  selectedId: number | null;
  onSelect: (id: number | null) => void;
  onRestore: (s: Submission) => void;
  languageNames: Record<number, string>;
  // canRestore — можно ли положить код попытки в редактор (есть код, язык
  // допустим на этом экране).
  canRestore: (s: Submission) => boolean;
}) {
  const selected = selectedId != null ? attempts.find((a) => a.id === selectedId) : undefined;

  if (selected) {
    return (
      <div className="flex min-w-0 flex-col gap-4 px-5 py-4">
        <div className="flex items-center gap-2">
          <Button type="button" variant="ghost" size="sm" onClick={() => onSelect(null)} className="-ml-2 gap-1.5 font-mono text-[12px]">
            <ArrowLeft className="size-3.5" />
            все попытки
          </Button>
          <span className="ml-auto font-mono text-[11px] text-muted-foreground">
            <LocalDateTime value={selected.created_at} />
          </span>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <StatusMark submission={selected} />
          <span className="font-mono text-[13px]">{submissionStatusLabel[selected.status]}</span>
          {selected.dry_run && <span className="font-mono text-[11px] text-muted-foreground">пробный запуск</span>}
          {selected.language_id != null && languageNames[selected.language_id] && (
            <span className="font-mono text-[11px] text-muted-foreground">· {languageNames[selected.language_id]}</span>
          )}
        </div>
        {selected.grade_comment && (
          <div className="rounded-md border p-3.5 text-[13px]">
            <Eyebrow tone="state">комментарий преподавателя</Eyebrow>
            <p className="mt-1.5">{selected.grade_comment}</p>
          </div>
        )}
        {selected.code != null && (
          <>
            <CodePane className="max-h-[50vh]">{selected.code}</CodePane>
            {canRestore(selected) && (
              <Button type="button" variant="outline" size="sm" onClick={() => onRestore(selected)} className="gap-1.5 self-start">
                <Undo2 className="size-3.5" />
                Восстановить в редактор
              </Button>
            )}
          </>
        )}
        <TestResultsPanel submission={selected} pending={false} />
      </div>
    );
  }

  if (attempts.length === 0) {
    return (
      <div className="px-5 py-6">
        <EmptyState icon={History} title="Попыток ещё не было" description="Запустите или отправьте решение — каждая попытка появится здесь с результатом тестов." />
      </div>
    );
  }

  return (
    <div className="flex flex-col">
      <ul className="divide-y">
        {attempts.map((a) => {
          const results = a.test_results ?? [];
          const passed = results.filter((r) => r.passed).length;
          return (
            <li key={a.id}>
              <button
                type="button"
                onClick={() => onSelect(a.id)}
                className="flex w-full min-w-0 items-center gap-3 px-5 py-3 text-left hover:bg-accent"
              >
                <StatusMark submission={a} />
                <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <span className="truncate text-[13px]">
                    {submissionStatusLabel[a.status]}
                    {a.dry_run && <span className="ml-2 font-mono text-[11px] text-muted-foreground">пробный</span>}
                  </span>
                  <span className="truncate font-mono text-[11px] text-muted-foreground">
                    <LocalDateTime value={a.created_at} />
                    {a.language_id != null && languageNames[a.language_id] ? ` · ${languageNames[a.language_id]}` : ""}
                  </span>
                </span>
                {results.length > 1 && (
                  <span className="shrink-0 font-mono text-[11.5px] text-muted-foreground">
                    {passed}/{results.length}
                  </span>
                )}
              </button>
            </li>
          );
        })}
      </ul>
      {total > attempts.length && (
        <p className="px-5 py-3 font-mono text-[11px] text-muted-foreground">
          Показаны последние {attempts.length} из {total}; все сдачи — в «Мои сабмиты».
        </p>
      )}
    </div>
  );
}

function StatusMark({ submission }: { submission: Submission }) {
  const cls = "size-4 shrink-0";
  switch (submission.status) {
    case "passed":
      return <Check className={cn(cls, "text-success")} aria-hidden="true" />;
    case "failed":
      return <X className={cn(cls, "text-destructive")} aria-hidden="true" />;
    default:
      return <Clock className={cn(cls, "text-state")} aria-hidden="true" />;
  }
}
