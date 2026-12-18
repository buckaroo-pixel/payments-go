import type { TestCase } from "@/entities/task";

/**
 * «Тест-кейсы» в шторке под редактором — все открытые кейсы задачи (в
 * условии — только первые как «Примеры»). Скрытые сервер студенту не
 * отдаёт; при отправке решение проверяется и на них.
 */
export function TestCasesList({ testCases }: { testCases: TestCase[] }) {
  const open = testCases.filter((tc) => !tc.hidden);
  if (open.length === 0) {
    return <p className="p-4 text-[13px] text-muted-foreground">Открытых тест-кейсов у задачи нет — решение проверяется на скрытых.</p>;
  }
  return (
    <div className="flex flex-col gap-3 p-4">
      <p className="text-[12.5px] text-muted-foreground">Открытые тест-кейсы; при отправке решение проверяется и на скрытых.</p>
      {open.map((tc, i) => (
        <div key={tc.id} className="overflow-hidden rounded-md border bg-card">
          <div className="border-b bg-muted px-3 py-1.5 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
            тест {i + 1}
          </div>
          <div className="grid grid-cols-1 divide-y sm:grid-cols-2 sm:divide-x sm:divide-y-0">
            <Block label="Входные данные" value={tc.input} />
            <Block label="Ожидаемый вывод" value={tc.expected_output} />
          </div>
        </div>
      ))}
    </div>
  );
}

function Block({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <div className="px-3 pt-2.5 font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-brand">{label}</div>
      <pre className="overflow-x-auto px-3 pt-1.5 pb-3 font-mono text-[12.5px] leading-[1.7]">{value === "" ? "—" : value}</pre>
    </div>
  );
}
