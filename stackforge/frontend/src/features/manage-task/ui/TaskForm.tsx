"use client";

import { useActionState, useEffect, useState } from "react";
import { withKeptForm } from "@/shared/lib/keep-form";
import { toast } from "sonner";
// Импорт из конкретных файлов, а не из барреля entities/task|lesson: те
// реэкспортируют "use server-only" api-модуль, который в клиентском
// компоненте тянет за собой весь граф и ломает сборку (см. entities/task/
// api/task-api.ts).
import { difficultyLabel, type Task, type TaskType, type CheckMode, type Difficulty } from "@/entities/task/model/types";
import type { Lesson } from "@/entities/lesson/model/types";
import type { TaskFormState } from "../api/manage-task";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Textarea } from "@/shared/ui/textarea";
import { MarkdownEditor } from "@/shared/ui/MarkdownEditor";
import { TASK_TEMPLATES } from "@/entities/task/model/templates";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";

const difficultyOptions = Object.entries(difficultyLabel) as [Difficulty, string][];

const initialState: TaskFormState = {};

export function TaskForm({
  action,
  task,
  initialType,
  allowTypeChange,
  lessons,
  submitLabel,
}: {
  action: (prevState: TaskFormState, formData: FormData) => Promise<TaskFormState>;
  // task — если задан, форма редактирует существующую задачу (slug скрыт,
  // он неизменен после создания).
  task?: Task;
  initialType: TaskType;
  // allowTypeChange — только для создания миссии вне курса: у курсовой
  // задачи тип всегда наследуется от курса, менять нечего.
  allowTypeChange: boolean;
  // lessons — только для курсовых задач; undefined у миссии вне курса, где
  // привязка к уроку невозможна в принципе (см. tasks.Service.checkLesson).
  lessons?: Lesson[];
  submitLabel: string;
}) {
  const [state, formAction, pending] = useActionState(withKeptForm(action), initialState);
  const [type, setType] = useState<TaskType>(initialType);
  const [checkMode, setCheckMode] = useState<CheckMode>(task?.check_mode ?? "auto");
  // Ручная проверка — только у задачи курса: её разбирает преподаватель
  // потока, у миссии вне курса его нет (то же правило в tasksdomain).
  const inCourse = lessons !== undefined || task?.course_id != null;

  useEffect(() => {
    if (state.error) toast.error(state.error);
    else if (state !== initialState) toast.success(task ? "Задача обновлена" : "Задача создана");
  }, [state, task]);

  return (
    <form action={formAction} className="flex flex-col gap-3">
      {allowTypeChange ? (
        <div className="flex flex-col gap-1 text-sm">
          <Label htmlFor="task-type">Тип</Label>
          <Select name="type" value={type} onValueChange={(v) => setType(v as TaskType)}>
            <SelectTrigger id="task-type" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="code_judge">Автопроверка кода</SelectItem>
              <SelectItem value="ssh_sandbox">SSH-песочница</SelectItem>
            </SelectContent>
          </Select>
        </div>
      ) : (
        <input type="hidden" name="type" value={type} />
      )}

      {!task && (
        <label className="flex flex-col gap-1 text-sm">
          Slug
          <Input name="slug" required />
        </label>
      )}

      <label className="flex flex-col gap-1 text-sm">
        Название
        <Input name="title" defaultValue={task?.title} required />
      </label>

      <div className="flex flex-col gap-1 text-sm">
        Условие
        <MarkdownEditor name="description" defaultValue={task?.description} minRows={12} templates={[TASK_TEMPLATES[type]]} />
      </div>

      <div className="flex flex-col gap-1 text-sm">
        <Label htmlFor="task-difficulty">Сложность</Label>
        <Select name="difficulty" defaultValue={task?.difficulty} required>
          <SelectTrigger id="task-difficulty" className="w-full">
            <SelectValue placeholder="Выберите сложность" />
          </SelectTrigger>
          <SelectContent>
            {difficultyOptions.map(([value, label]) => (
              <SelectItem key={value} value={value}>
                {label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      {lessons && (
        <div className="flex flex-col gap-1 text-sm">
          <Label htmlFor="task-lesson">Урок (необязательно)</Label>
          <Select
            name="lesson_id"
            // Если в курсе ровно один урок — он и есть разумный default,
            // а не "без урока" (единственный текущий вызывающий,
            // AdminCourseDetailView, передаёт сюда все уроки курса —
            // привязка к конкретному уроку создаётся мастером, см.
            // widgets/lesson-constructor, эта форма его не переиспользует).
            // "none" — сентинел: Radix запрещает пустую строку как значение
            // SelectItem.
            defaultValue={String(task?.lesson_id ?? (lessons.length === 1 ? lessons[0].id : "none"))}
          >
            <SelectTrigger id="task-lesson" className="w-full">
              <SelectValue placeholder="Без урока" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="none">Без урока</SelectItem>
              {lessons.map((l) => (
                <SelectItem key={l.id} value={String(l.id)}>
                  {l.title}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}

      {type === "code_judge" && (
        <>
          <label className="flex flex-col gap-1 text-sm">
            ID языка выполнения
            <Input name="language_id" type="number" defaultValue={task?.language_id} required />
            <p className="text-xs text-muted-foreground">
              Числовой идентификатор языка в таблице поддерживаемых языков движка автопроверки.
            </p>
          </label>
          <label className="flex flex-col gap-1 text-sm">
            Лимит времени на выполнение, сек (необязательно)
            <Input name="cpu_time_limit" type="number" step="0.1" defaultValue={task?.cpu_time_limit} />
          </label>
        </>
      )}

      {type === "ssh_sandbox" && (
        <>
          <div className="flex flex-col gap-1 text-sm">
            <Label htmlFor="task-check-mode">Проверка</Label>
            <Select name="check_mode" value={checkMode} onValueChange={(v) => setCheckMode(v as CheckMode)}>
              <SelectTrigger id="task-check-mode" className="w-full">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="auto">Авто (checker_script)</SelectItem>
                {inCourse && <SelectItem value="manual">Ручная</SelectItem>}
              </SelectContent>
            </Select>
            {!inCourse && (
              <p className="text-xs text-muted-foreground">Ручная проверка есть только у задач курса — её разбирает преподаватель потока.</p>
            )}
          </div>
          {checkMode === "auto" && (
            <label className="flex flex-col gap-1 text-sm">
              Checker script (bash, читает stdin)
              <Textarea
                name="checker_script"
                defaultValue={task?.checker_script}
                rows={4}
                className="font-mono text-xs"
              />
            </label>
          )}
          {checkMode === "manual" && (
            <label className="flex flex-col gap-1 text-sm">
              Diagnostic script (необязательно)
              <Textarea
                name="diagnostic_script"
                defaultValue={task?.diagnostic_script}
                rows={4}
                className="font-mono text-xs"
              />
            </label>
          )}
          <label className="flex flex-col gap-1 text-sm">
            TTL песочницы, минут (необязательно)
            <Input name="sandbox_ttl_minutes" type="number" defaultValue={task?.sandbox_ttl_minutes} />
          </label>
        </>
      )}

      <Button type="submit" disabled={pending} className="self-start">
        {pending ? "Сохраняем…" : submitLabel}
      </Button>
      {state.error && <p className="text-sm text-danger">{state.error}</p>}
    </form>
  );
}
