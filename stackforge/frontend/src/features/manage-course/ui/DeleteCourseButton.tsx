"use client";

import { deleteCourse } from "../api/manage-course";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";

export function DeleteCourseButton({ courseId }: { courseId: number }) {
  return (
    <ConfirmDialog
      trigger={
        <Button type="button" variant="ghost" size="sm" className="text-danger hover:text-danger">
          Удалить курс
        </Button>
      }
      title="Удалить курс?"
      description="Курс, его уроки и записи студентов будут удалены без возможности восстановления."
      confirmLabel="Удалить"
      pendingLabel="Удаляем…"
      onConfirm={() => deleteCourse(courseId)}
    />
  );
}
