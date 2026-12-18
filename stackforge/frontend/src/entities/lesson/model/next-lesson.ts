import type { LessonListItem } from "./types";

// findNextLesson — урок, с которого студенту продолжать: первый по порядку
// оглавления, где есть задачи и не все решены. Теория без задачи статуса не
// имеет — «следующим» не бывает. null — продолжать нечего (всё пройдено или
// задач в уроках нет).
export function findNextLesson(lessons: LessonListItem[]): LessonListItem | null {
  return [...lessons].sort((a, b) => a.position - b.position).find((l) => l.has_tasks && l.tasks_passed < l.tasks_total) ?? null;
}
