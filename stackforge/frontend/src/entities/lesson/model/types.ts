import type { Task } from "@/entities/task";

export type LessonState = "draft" | "published";

// LessonModule — раздел курса: подпись на подряд идущих уроках. Порядок
// уроков один на курс; курс без разделов работает как раньше.
export interface LessonModule {
  id: number;
  course_id: number;
  title: string;
  position: number;
}

export interface Lesson {
  id: number;
  course_id: number;
  slug: string;
  title: string;
  theory: string;
  position: number;
  // draft — урок скрыт от студентов и преподавателей, его видит только админ.
  state: LessonState;
  // Раздел курса (необязателен); null — урок без раздела.
  module_id: number | null;
  created_at: string;
  updated_at: string;
}

// LessonDetail — урок вместе со своей практикой (см. GET /lessons/{id} на
// core-api): студенту незачем делать два отдельных запроса.
export interface LessonDetail extends Lesson {
  tasks: Task[];
}

// LessonListItem — урок в оглавлении курса вместе со статусом по задачам
// (см. GET /courses/{id}/lessons на core-api, handleListLessonsByCourse).
// has_tasks различает "урок без задачи" (0/0) от "есть задачи, но 0 решено" —
// у обоих tasks_passed=0. Нет отдельного поля "пройдено N из M уроков" —
// урок-теория без задачи статуса не имеет, такое число было бы неточным.
export interface LessonListItem extends Lesson {
  has_tasks: boolean;
  tasks_total: number;
  tasks_passed: number;
  // schedule — расписание урока в потоке студента (нет у самостоятельного курса и у
  // урока без дат). Подсказка, не замок: урок доступен всегда.
  schedule?: LessonSchedule;
}

// ScheduleState — состояние урока по расписанию потока (считает сервер):
// upcoming — ещё не открыт по плану, open — идёт, due_soon — срок через двое
// суток или меньше, overdue — срок прошёл, а задачи не сданы, done — сдан.
export type ScheduleState = "upcoming" | "open" | "due_soon" | "overdue" | "done";

export interface LessonSchedule {
  opens_at?: string;
  due_at?: string;
  state: ScheduleState;
}

// LessonsByCourse — оглавление целиком: список уроков + прогресс курса по
// ВСЕМ его задачам (не по сумме задач уроков — у курса бывают задачи вне
// уроков), одно и то же число, что двигает и процент энролла.
export interface LessonsByCourse {
  course_tasks_total: number;
  course_tasks_passed: number;
  lessons: LessonListItem[];
  // Разделы курса в порядке автора; студенту — только с видимыми уроками.
  modules: LessonModule[];
}
