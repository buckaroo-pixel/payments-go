"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { cn } from "cn";
import type { GroupSchedule } from "@/entities/group";
import { saveSchedule } from "@/features/edit-schedule/api/save-schedule";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";

interface Row {
  lessonId: number;
  title: string;
  opens: string; // значение datetime-local («ГГГГ-ММ-ДДTЧЧ:ММ» в поясе браузера), пусто — не задано
  due: string;
}

const pad = (n: number) => String(n).padStart(2, "0");

// toLocalInput — ISO (UTC) → значение поля datetime-local в поясе браузера.
function toLocalInput(iso: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// toIso — значение datetime-local (пояс браузера) → ISO в UTC; пусто → null.
function toIso(local: string): string | null {
  return local ? new Date(local).toISOString() : null;
}

// ScheduleEditor — расписание потока: у каждого урока дата открытия и срок (обе
// необязательные). Это подсказки студентам и основа пометок «просрочено» в журнале;
// урок доступен всегда. Время вводится в часовом поясе браузера преподавателя, на
// сервере хранится в UTC. Сохраняется всё расписание целиком.
export function ScheduleEditor({ groupId, schedule }: { groupId: number; schedule: GroupSchedule }) {
  const [rows, setRows] = useState<Row[]>(() =>
    schedule.lessons.map((l) => ({ lessonId: l.lesson_id, title: l.title, opens: toLocalInput(l.opens_at), due: toLocalInput(l.due_at) })),
  );
  const [pending, startTransition] = useTransition();

  const invalid = (r: Row) => r.opens !== "" && r.due !== "" && new Date(r.opens) > new Date(r.due);
  const hasInvalid = rows.some(invalid);

  function patch(i: number, change: Partial<Row>) {
    setRows((prev) => prev.map((r, k) => (k === i ? { ...r, ...change } : r)));
  }

  function save() {
    startTransition(async () => {
      const items = rows.filter((r) => r.opens || r.due).map((r) => ({ lesson_id: r.lessonId, opens_at: toIso(r.opens), due_at: toIso(r.due) }));
      const res = await saveSchedule(groupId, items);
      if (res.error) toast.error(res.error);
      else toast.success("Расписание сохранено");
    });
  }

  return (
    <div className="flex flex-col gap-4">
      <p className="max-w-[70ch] text-[13px] text-muted-foreground">
        Даты — подсказки для студентов потока: «откроется…» и «срок…», а в журнале — пометки о просрочке. Урок при этом доступен всегда, ничего не
        блокируется. Время указывается в вашем часовом поясе.
      </p>
      <ol className="divide-y rounded border">
        {rows.map((r, i) => (
          <li key={r.lessonId} className="grid gap-3 p-4 sm:grid-cols-[minmax(0,1fr)_auto_auto] sm:items-end">
            <div className="min-w-0">
              <span className="mr-2 font-mono text-[13px] text-muted-foreground">{i + 1}.</span>
              <span className="text-sm">{r.title}</span>
              {invalid(r) && <p className="mt-1 text-[12.5px] text-destructive">Урок не может открываться позже срока.</p>}
            </div>
            <label className="flex flex-col gap-1 text-[12px] text-muted-foreground">
              Открывается
              <Input
                type="datetime-local"
                value={r.opens}
                onChange={(e) => patch(i, { opens: e.target.value })}
                className={cn("h-9 w-[210px]", invalid(r) && "border-destructive")}
              />
            </label>
            <label className="flex flex-col gap-1 text-[12px] text-muted-foreground">
              Срок сдачи
              <Input
                type="datetime-local"
                value={r.due}
                onChange={(e) => patch(i, { due: e.target.value })}
                className={cn("h-9 w-[210px]", invalid(r) && "border-destructive")}
              />
            </label>
          </li>
        ))}
      </ol>
      <div className="flex items-center gap-3">
        <Button type="button" disabled={pending || hasInvalid} onClick={save}>
          {pending ? "Сохраняем…" : "Сохранить расписание"}
        </Button>
        <Button
          type="button"
          variant="ghost"
          disabled={pending || rows.every((r) => !r.opens && !r.due)}
          onClick={() => setRows((prev) => prev.map((r) => ({ ...r, opens: "", due: "" })))}
        >
          Очистить все даты
        </Button>
      </div>
    </div>
  );
}
