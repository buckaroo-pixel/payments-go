"use client";

import { useMemo, useState } from "react";
import { Check, Search } from "lucide-react";
import { cn } from "cn";
import {
  DIFFICULTIES,
  difficultyLabel,
  taskTypeLabel,
  tierLabel,
  type Difficulty,
  type Task,
} from "@/entities/task/model/types";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

const MAX_RESULTS = 8;

export function DuelTaskPicker({
  id,
  tasks,
  value,
  onValueChange,
}: {
  id: string;
  tasks: Task[];
  value: string;
  onValueChange: (value: string) => void;
}) {
  const [query, setQuery] = useState("");
  const [difficulty, setDifficulty] = useState<Difficulty | "all">("all");
  const selected = tasks.find((task) => String(task.id) === value) ?? tasks[0];
  const availableDifficulties = DIFFICULTIES.filter((item) => tasks.some((task) => task.difficulty === item));

  const filtered = useMemo(() => {
    const normalized = query.trim().toLocaleLowerCase("ru-RU");
    return tasks.filter((task) => {
      if (difficulty !== "all" && task.difficulty !== difficulty) return false;
      if (!normalized) return true;
      const searchable = [task.title, difficultyLabel[task.difficulty], taskTypeLabel[task.type], ...(task.tags ?? [])]
        .join(" ")
        .toLocaleLowerCase("ru-RU");
      return searchable.includes(normalized);
    });
  }, [difficulty, query, tasks]);

  function chooseDifficulty(next: Difficulty | "all") {
    setDifficulty(next);
    const matching = next === "all" ? tasks : tasks.filter((task) => task.difficulty === next);
    if (selected && !matching.some((task) => task.id === selected.id) && matching[0]) {
      onValueChange(String(matching[0].id));
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <input type="hidden" name="task_id" value={selected?.id ?? ""} />
      <div className="flex items-center justify-between gap-3">
        <Label htmlFor={id}>Задача</Label>
        {selected && (
          <span className="min-w-0 truncate font-mono text-[10.5px] text-muted-foreground">
            выбрана: {selected.title}
          </span>
        )}
      </div>
      <div className="overflow-hidden rounded-md border bg-card">
        <div className="border-b p-2.5">
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input
              id={id}
              type="search"
              autoComplete="off"
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="Название, тип или тег"
              className="h-9 pl-8"
            />
          </div>
          <div className="mt-2 flex gap-1 overflow-x-auto" aria-label="Сложность задачи">
            <button
              type="button"
              onClick={() => chooseDifficulty("all")}
              className={cn(
                "shrink-0 rounded px-2 py-1 font-mono text-[10.5px] text-muted-foreground hover:bg-muted",
                difficulty === "all" && "bg-brand-soft text-brand",
              )}
            >
              все
            </button>
            {availableDifficulties.map((item) => (
              <button
                key={item}
                type="button"
                onClick={() => chooseDifficulty(item)}
                className={cn(
                  "shrink-0 rounded px-2 py-1 font-mono text-[10.5px] text-muted-foreground hover:bg-muted",
                  difficulty === item && "bg-brand-soft text-brand",
                )}
              >
                {difficultyLabel[item]}
              </button>
            ))}
          </div>
        </div>

        <div className="max-h-48 overflow-y-auto" role="listbox" aria-label="Задачи для дуэли">
          {filtered.length === 0 ? (
            <p className="px-3 py-5 text-center text-xs text-muted-foreground">Подходящих задач нет</p>
          ) : (
            filtered.slice(0, MAX_RESULTS).map((task) => {
              const active = selected?.id === task.id;
              const level = tierLabel(task);
              return (
                <button
                  key={task.id}
                  type="button"
                  role="option"
                  aria-selected={active}
                  onClick={() => onValueChange(String(task.id))}
                  className={cn(
                    "flex w-full items-center gap-2 border-b px-3 py-2.5 text-left last:border-b-0 hover:bg-muted/70",
                    active && "bg-brand-soft hover:bg-brand-soft",
                  )}
                >
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-mono text-[12.5px]">{task.title}</span>
                    <span className="mt-0.5 block text-[10.5px] text-muted-foreground">
                      {difficultyLabel[task.difficulty]} · {taskTypeLabel[task.type]}{level && ` · ${level}`}
                    </span>
                  </span>
                  {active && <Check className="size-4 shrink-0 text-brand" aria-hidden />}
                </button>
              );
            })
          )}
        </div>
        {filtered.length > MAX_RESULTS && (
          <div className="border-t px-3 py-2 text-center text-[10.5px] text-muted-foreground">
            Ещё {filtered.length - MAX_RESULTS} — уточните поиск
          </div>
        )}
      </div>
    </div>
  );
}
