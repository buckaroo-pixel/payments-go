import Link from "next/link";
import { Check, Clock, X } from "lucide-react";
import { cn } from "cn";
import type { GroupJournal, JournalCellStatus } from "@/entities/group";
import { profileHref } from "@/entities/user";
import { plural } from "@/shared/lib";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

type Cell = GroupJournal["rows"][number]["cells"][number];

function cellTitle(c: Cell, task: string): string {
  const tries = `${c.attempts} ${plural(c.attempts, ["попытка", "попытки", "попыток"])}`;
  const suffix = c.overdue ? " · просрочено" : c.late ? " · сдано после срока" : "";
  const state: Record<JournalCellStatus, string> = {
    passed: `зачтено · ${tries}`,
    review: "ждёт проверки",
    failed: `не зачтено · ${tries}`,
    none: "не приступал",
  };
  return `${task}: ${state[c.status]}${suffix}`;
}

function CellMark({ cell }: { cell: Cell }) {
  switch (cell.status) {
    case "passed":
      // Сдано после срока — та же галочка, но приглушённая: видно «сдано, но поздно».
      return <Check className={cn("size-4 text-success", cell.late && "opacity-50")} aria-label={cell.late ? "зачтено после срока" : "зачтено"} />;
    case "review":
      return <Clock className="size-4 text-state" aria-label="на проверке" />;
    case "failed":
      return (
        <span className="flex items-center gap-0.5 text-destructive">
          <X className="size-3.5" aria-label="не зачтено" />
          <span className="font-mono text-[10.5px]">{cell.attempts}</span>
        </span>
      );
    default:
      // Не приступал: после срока урока точка заменяется восклицательным знаком.
      return cell.overdue ? <span className="font-mono text-[13px] text-state" aria-label="просрочено">!</span> : <span className="text-muted-foreground/50">·</span>;
  }
}

// JournalTable — журнал потока: строки — студенты (порядок ведомости с
// сервера), столбцы — задачи курса, сгруппированные по урокам (номер
// «урок.задача», полное название — в подсказке). Ячейка с попытками ведёт
// в сдачи студента по задаче. Первый столбец и шапка закреплены при
// прокрутке — курс на десятки задач в ширину не влезает.
export function JournalTable({ journal }: { journal: GroupJournal }) {
  const tasks = journal.sections.flatMap((s, si) => s.tasks.map((t, ti) => ({ ...t, label: `${si + 1}.${ti + 1}` })));
  const courseId = journal.group.course_id;
  // Граница урока — вертикальная линия после его последней задачи.
  const sectionEnds = new Set(journal.sections.map((s) => s.tasks.at(-1)?.id));

  return (
    <div className="max-h-[calc(100dvh-16rem)] overflow-auto rounded-xl border bg-card">
      <table className="w-max min-w-full border-separate border-spacing-0 text-[13px]">
        <thead className="sticky top-0 z-20 bg-card">
          <tr>
            <th rowSpan={2} className="sticky left-0 z-30 min-w-56 border-r border-b bg-card px-4 py-2 text-left align-bottom">
              <span className="font-mono text-[10.5px] font-bold tracking-[0.12em] text-muted-foreground uppercase">студент</span>
            </th>
            {journal.sections.map((s, si) => (
              <th
                key={s.lesson_id ?? `loose-${si}`}
                colSpan={s.tasks.length}
                title={s.title}
                className="max-w-0 truncate border-r border-b px-2 py-1.5 text-left font-mono text-[11px] font-normal text-muted-foreground"
              >
                {si + 1}. {s.title}
                {s.due_at && (
                  <span className="block text-[10px] opacity-80">
                    до <LocalDateTime value={s.due_at} options={{ day: "numeric", month: "short" }} />
                  </span>
                )}
              </th>
            ))}
            <th rowSpan={2} className="border-b px-3 py-2 text-right align-bottom font-mono text-[10.5px] font-bold tracking-[0.12em] text-muted-foreground uppercase">
              решено
            </th>
            <th rowSpan={2} className="border-b px-3 py-2 text-right align-bottom font-mono text-[10.5px] font-bold tracking-[0.12em] text-muted-foreground uppercase">
              очки
            </th>
            <th rowSpan={2} className="border-b px-4 py-2 text-right align-bottom font-mono text-[10.5px] font-bold tracking-[0.12em] text-muted-foreground uppercase">
              прогресс
            </th>
          </tr>
          <tr>
            {tasks.map((t, i) => {
              const lastInSection = sectionEnds.has(t.id);
              return (
                <th
                  key={t.id}
                  title={`${t.title} · ${t.points} ${plural(t.points, ["очко", "очка", "очков"])}`}
                  className={cn("w-10 border-b px-1 py-1.5 text-center font-mono text-[11px] font-normal", lastInSection && i < tasks.length - 1 && "border-r")}
                >
                  {t.label}
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {journal.rows.map((row) => (
            <tr key={row.user_id} className="group hover:bg-muted/50">
              <td className="sticky left-0 z-10 border-r border-b bg-card px-4 py-2 group-hover:bg-muted">
                <div className="truncate">{row.full_name || <span className="text-muted-foreground">имя не указано</span>}</div>
                <Link href={profileHref(row.nickname)} className="font-mono text-[11.5px] text-muted-foreground hover:text-brand">
                  @{row.nickname}
                </Link>
              </td>
              {row.cells.map((c, i) => {
                const t = tasks[i];
                const lastInSection = sectionEnds.has(t.id);
                const mark = <CellMark cell={c} />;
                return (
                  <td
                    key={t.id}
                    title={cellTitle(c, t.title)}
                    className={cn("border-b text-center", lastInSection && i < tasks.length - 1 && "border-r", c.overdue && "bg-state-soft")}
                  >
                    {c.attempts > 0 ? (
                      <Link
                        href={`/courses/${courseId}/tasks/${t.id}/submissions?student=${row.user_id}`}
                        className="flex h-10 items-center justify-center hover:bg-brand-soft"
                      >
                        {mark}
                      </Link>
                    ) : (
                      <span className="flex h-10 items-center justify-center">{mark}</span>
                    )}
                  </td>
                );
              })}
              <td className="border-b px-3 text-right font-mono">
                {row.solved}
                <span className="text-muted-foreground">/{journal.task_count}</span>
              </td>
              <td className="border-b px-3 text-right font-mono">{row.points}</td>
              <td className="border-b px-4 text-right font-mono">{row.progress}%</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
