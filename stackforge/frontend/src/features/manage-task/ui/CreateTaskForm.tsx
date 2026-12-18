"use client";

import { createTask } from "../api/manage-task";
import { TaskForm } from "./TaskForm";
import type { CourseType } from "@/entities/course";
import type { Lesson } from "@/entities/lesson";

// CreateTaskForm — задача внутри курса: тип наследуется от курса (нельзя
// выбрать другой, см. tasks.Service.Create), поле type в форме скрыто.
export function CreateTaskForm({
  courseId,
  courseType,
  lessons,
}: {
  courseId: number;
  courseType: CourseType;
  lessons: Lesson[];
}) {
  const action = createTask.bind(null, courseId);
  return (
    <TaskForm
      action={action}
      initialType={courseType}
      allowTypeChange={false}
      lessons={lessons}
      submitLabel="Создать задачу"
    />
  );
}
