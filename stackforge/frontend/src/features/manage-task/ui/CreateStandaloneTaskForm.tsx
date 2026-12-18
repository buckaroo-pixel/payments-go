"use client";

import { createStandaloneTask } from "../api/manage-task";
import { TaskForm } from "./TaskForm";

// CreateStandaloneTaskForm — миссия вне курса: тип неоткуда унаследовать,
// админ выбирает его явно (см. tasks.Service.CreateStandalone).
export function CreateStandaloneTaskForm() {
  return (
    <TaskForm action={createStandaloneTask} initialType="code_judge" allowTypeChange submitLabel="Создать миссию" />
  );
}
