"use client";

import { deleteTask } from "../api/manage-task";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";

export function DeleteTaskButton({ taskId, redirectTo }: { taskId: number; redirectTo: string }) {
  return (
    <ConfirmDialog
      trigger={
        <Button type="button" variant="ghost" size="sm" className="text-danger hover:text-danger">
          Удалить задачу
        </Button>
      }
      title="Удалить задачу?"
      description="Задача, её тест-кейсы и сдачи будут удалены без возможности восстановления."
      confirmLabel="Удалить"
      pendingLabel="Удаляем…"
      onConfirm={() => deleteTask(taskId, redirectTo)}
    />
  );
}
