import { Check, X } from "lucide-react";
import type { Submission } from "@/entities/submission";
import { cn } from "cn";
import { CodePane, Eyebrow } from "@/shared/ui/kit";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

/**
 * Панель прогона под редактором/песочницей. Три состояния:
 *  - "ждёт ручной проверки" — status=manual_review, список тестов не
 *    показываем вовсе (см. CLAUDE.md, "Шаг 3": "вместо списка тестов
 *    состояние с временем отправки");
 *  - один синтезированный результат (старый чекер без CHECK-строк) —
 *    одну строку "тест 1" не рисуем, это выглядит как поломка; вместо
 *    списка — "прогон завершён/упал" плюс вывод;
 *  - обычный список — упавшие раскрыты по умолчанию (нативный <details>,
 *    без своего JS на раскрытие), пройденные свёрнуты.
 */
export function TestResultsPanel({ submission, pending }: { submission: Submission | null; pending: boolean }) {
  if (pending) {
    return (
      <div className="rounded-md border p-3.5">
        <div className="flex items-center gap-2.5">
          <span className="size-2 animate-pulse rounded-full bg-state" aria-hidden="true" />
          <span className="text-[13px] text-muted-foreground">прогон выполняется…</span>
        </div>
      </div>
    );
  }

  if (!submission) return null;

  if (submission.status === "manual_review") {
    return (
      <div className="rounded-md border p-3.5">
        <p className="text-[13px]">Отправлено на проверку преподавателю</p>
        <p className="mt-1 font-mono text-[11px] text-muted-foreground">
          <LocalDateTime value={submission.updated_at} />
        </p>
      </div>
    );
  }

  const results = submission.test_results ?? [];
  if (results.length === 0) return null;

  // Один синтезированный результат — старый чекер без CHECK-строк
  // (см. backend, parseCheckerResults): список из одного пункта выглядит
  // как поломка, показываем как единый итог прогона.
  if (results.length === 1) {
    const r = results[0];
    return (
      <div className="rounded-md border p-3.5">
        <div className="flex items-center gap-2.5">
          {r.passed ? (
            <Check className="size-3.5 shrink-0 text-success" />
          ) : (
            <X className="size-3.5 shrink-0 text-destructive" />
          )}
          <span className="text-[13px]">{r.passed ? "Прогон завершён" : "Прогон упал"}</span>
          {submission.dry_run && <span className="text-[12px] text-muted-foreground">— пробный запуск, не засчитано</span>}
        </div>
        {r.output && <CodePane className="mt-2 max-h-40">{r.output}</CodePane>}
      </div>
    );
  }

  const passedCount = results.filter((r) => r.passed).length;
  const totalMs = results.reduce((sum, r) => sum + (r.duration_ms ?? 0), 0);

  return (
    <div className="rounded-md border p-3.5">
      <div className="flex items-center gap-2">
        <Eyebrow tone="brand">тесты</Eyebrow>
        {submission.dry_run && <span className="text-[11.5px] text-muted-foreground">пробный запуск, не засчитано</span>}
        <span className="ml-auto font-mono text-[11px] text-muted-foreground">
          {passedCount} из {results.length}
          {totalMs > 0 ? ` · ${(totalMs / 1000).toFixed(1)}с` : ""}
        </span>
      </div>
      <div className="divide-y">
        {results.map((r, i) => (
          <details key={`${r.name}-${i}`} open={!r.passed} className="group py-2 first:pt-2.5">
            <summary className="flex cursor-pointer list-none items-center gap-2.5">
              {r.passed ? (
                <Check className="size-3.5 shrink-0 text-success" />
              ) : (
                <X className="size-3.5 shrink-0 text-destructive" />
              )}
              <span className={cn("flex-1 truncate text-[13px]", r.passed && "text-muted-foreground")}>{r.name}</span>
              {r.duration_ms != null && (
                <span className="w-16 shrink-0 text-right font-mono text-[11px] text-muted-foreground">
                  {(r.duration_ms / 1000).toFixed(2)}с
                </span>
              )}
            </summary>
            {r.output && !r.passed && <CodePane className="mt-2 max-h-40">{r.output}</CodePane>}
          </details>
        ))}
      </div>
    </div>
  );
}
