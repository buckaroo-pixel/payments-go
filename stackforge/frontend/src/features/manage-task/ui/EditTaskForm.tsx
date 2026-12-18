"use client";

import { updateTask } from "../api/manage-task";
import { TaskForm } from "./TaskForm";
import type { Task } from "@/entities/task";
import type { Lesson } from "@/entities/lesson";

export function EditTaskForm({ task, lessons }: { task: Task; lessons?: Lesson[] }) {
  const action = updateTask.bind(null, task.id);
  return (
    <TaskForm
      action={action}
      task={task}
      initialType={task.type}
      allowTypeChange={false}
      lessons={lessons}
      submitLabel="Сохранить"
    />
  );
}
