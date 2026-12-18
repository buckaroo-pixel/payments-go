import type { TestCase } from "../model/types";

const MAX_EXAMPLES = 3;

// Примеры к условию — из открытых тест-кейсов задачи, а не отдельным текстом
// в описании: один источник, пример не разойдётся с тем, что проверяет
// Judge0. Скрытые кейсы студенту core-api и не отдаёт; здесь — страховка.
export function TaskExamples({ testCases }: { testCases: TestCase[] }) {
  const examples = testCases.filter((tc) => !tc.hidden).slice(0, MAX_EXAMPLES);
  if (examples.length === 0) return null;
  return (
    <section className="mt-5 flex flex-col gap-3">
      <h3 className="font-mono text-[16px] font-bold tracking-tight">{examples.length > 1 ? "Примеры" : "Пример"}</h3>
      {examples.map((ex, i) => (
        <div key={ex.id} className="overflow-hidden rounded-md border bg-card">
          {examples.length > 1 && (
            <div className="border-b bg-muted px-3 py-1.5 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
              пример {i + 1}
            </div>
          )}
          <div className="grid grid-cols-1 divide-y sm:grid-cols-2 sm:divide-x sm:divide-y-0">
            <ExampleBlock label="Входные данные" value={ex.input} />
            <ExampleBlock label="Выходные данные" value={ex.expected_output} />
          </div>
        </div>
      ))}
    </section>
  );
}

function ExampleBlock({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <div className="px-3 pt-2.5 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-brand">{label}</div>
      <pre className="overflow-x-auto px-3 pt-1.5 pb-3 font-mono text-[12.5px] leading-[1.7]">{value === "" ? "—" : value}</pre>
    </div>
  );
}
