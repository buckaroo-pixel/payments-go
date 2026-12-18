import Link from "next/link";
import { Check, CircleAlert, Loader2 } from "lucide-react";
import type { AssistantCard } from "@/entities/assistant-message";

// Шаг работы агента в ленте: пока вызов инструмента идёт — running.
export interface StepView {
  id: string;
  name: string;
  label: string;
  status: "running" | "done" | "error";
  summary: string;
  cards: AssistantCard[];
}

// Что делает агент: каждый вызов инструмента — строка «подпись · итог» со
// спиннером/галочкой, под ней найденные карточки (задачи и т.п.) ссылками.
// Карточки собирает сервер из данных инструмента, не модель.
export function AgentSteps({ steps }: { steps: StepView[] }) {
  if (steps.length === 0) return null;
  return (
    <div className="mb-3 flex flex-col gap-2.5" aria-live="polite">
      {steps.map((step) => (
        <div key={step.id}>
          <div className="flex items-center gap-2 text-sm text-muted-foreground">
            {step.status === "running" ? (
              <Loader2 className="size-3.5 shrink-0 animate-spin" aria-label="Выполняется" />
            ) : step.status === "error" ? (
              <CircleAlert className="size-3.5 shrink-0 text-destructive" aria-label="Не удалось" />
            ) : (
              <Check className="size-3.5 shrink-0 text-success" aria-label="Готово" />
            )}
            <span className="min-w-0 truncate">{step.label}</span>
            {step.status !== "running" && step.summary && (
              <span className="shrink-0 font-mono text-xs">· {step.summary}</span>
            )}
          </div>
          {step.cards.length > 0 && (
            <ul className="mt-2 grid grid-cols-1 gap-2 sm:grid-cols-2">
              {step.cards.map((card) => (
                <li key={`${card.kind}-${card.id}`} className="min-w-0">
                  <Link
                    href={card.href}
                    className="flex h-full flex-col gap-0.5 rounded-md border bg-card px-3 py-2 transition-colors hover:bg-muted"
                  >
                    <span className="truncate text-sm text-foreground">{card.title}</span>
                    {card.meta && <span className="truncate font-mono text-xs text-muted-foreground">{card.meta}</span>}
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </div>
      ))}
    </div>
  );
}
