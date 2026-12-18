"use client";

import { useState } from "react";
import { useFormStatus } from "react-dom";
import { MoreHorizontal } from "lucide-react";
import { deleteLesson } from "@/features/manage-lesson/api/manage-lesson";
import { deleteTask } from "@/features/manage-task/api/manage-task";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/shared/ui/dropdown-menu";

type Target = "task" | "lesson";

// Удаление в конструкторе — не главное действие экрана: спрятано в меню
// "⋯" и требует подтверждения (раньше две красные кнопки стояли на уровне
// заголовка и удаляли без вопросов, ревью волны 2).
export function DangerMenu({
  courseId,
  lessonId,
  taskId,
  taskRedirectTo,
}: {
  courseId: number;
  lessonId?: number;
  taskId?: number;
  taskRedirectTo: string;
}) {
  const [target, setTarget] = useState<Target | null>(null);
  if (!lessonId && !taskId) return null;

  const action =
    target === "task" && taskId ? deleteTask.bind(null, taskId, taskRedirectTo) : target === "lesson" && lessonId ? deleteLesson.bind(null, lessonId, courseId) : undefined;

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button variant="outline" size="icon" className="size-9 shrink-0" aria-label="Ещё">
            <MoreHorizontal className="size-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {taskId && <DropdownMenuItem onSelect={() => setTarget("task")}>Удалить задачу…</DropdownMenuItem>}
          {lessonId && <DropdownMenuItem onSelect={() => setTarget("lesson")}>Удалить урок…</DropdownMenuItem>}
        </DropdownMenuContent>
      </DropdownMenu>

      <Dialog open={target !== null} onOpenChange={(open) => !open && setTarget(null)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="font-mono text-[16px] font-bold">{target === "lesson" ? "Удалить урок?" : "Удалить задачу?"}</DialogTitle>
            <DialogDescription>
              {target === "lesson"
                ? "Урок удалится вместе с его теорией и задачей. Сдачи студентов по ней тоже пропадут."
                : "Задача удалится вместе с тест-кейсами и чекером. Сдачи студентов по ней тоже пропадут."}
            </DialogDescription>
          </DialogHeader>
          <form action={action}>
            <DialogFooter>
              <DangerFooter onCancel={() => setTarget(null)} />
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

// Пока удаление идёт, обе кнопки заблокированы: повторный «Удалить» отправил
// бы второй DELETE, а «Отмена» закрыла бы диалог посреди запроса.
function DangerFooter({ onCancel }: { onCancel: () => void }) {
  const { pending } = useFormStatus();
  return (
    <>
      <Button type="button" variant="outline" onClick={onCancel} disabled={pending}>
        Отмена
      </Button>
      <Button type="submit" variant="destructive" disabled={pending}>
        {pending ? "Удаление…" : "Удалить"}
      </Button>
    </>
  );
}
