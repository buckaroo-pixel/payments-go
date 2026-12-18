export interface Group {
  id: number;
  name: string;
  institution: string;
  term: string;
  course_id: number;
  owner_id: number;
  created_at: string;
}

export interface GroupSummary {
  member_count: number;
  average_progress: number;
  solved_total: number;
  in_review_count: number;
}

export type AttentionKind = "stuck_test" | "inactive";

export interface Attention {
  type: AttentionKind;
  test_name?: string;
  attempts?: number;
  days?: number;
  // task_id — только у type="stuck_test", задача для ссылки "посмотреть
  // попытки" (см. widgets/group-roster).
  task_id?: number;
}

export interface GroupRosterEntry {
  user_id: number;
  nickname: string;
  progress_pct: number;
  solved_count: number;
  attention?: Attention;
}

export interface PendingGroupSubmission {
  submission_id: number;
  user_id: number;
  task_id: number;
  task_title: string;
  submitted_at: string;
}

// JournalCellStatus — состояние ячейки журнала: зачтено / ждёт ручной
// проверки / сдачи есть, зачёта нет / не приступал (правило — backend,
// groupsdomain.CellInput.Status).
export type JournalCellStatus = "passed" | "review" | "failed" | "none";

// GroupJournal — GET /groups/{id}/journal: разделы-уроки со столбцами-
// задачами (порядок курса) и строки участников (порядок ведомости: по
// фамилии, без имени — по нику в конце). cells строки выровнены по задачам
// разделов подряд.
export interface GroupJournal {
  group: { id: number; name: string; institution: string; term: string; course_id: number };
  course_title: string;
  // opens_at/due_at — расписание урока в потоке (нет — не задано).
  sections: { lesson_id?: number; title: string; opens_at?: string; due_at?: string; tasks: { id: number; title: string; points: number }[] }[];
  rows: {
    user_id: number;
    nickname: string;
    full_name: string;
    progress: number;
    solved: number;
    points: number;
    // overdue — срок урока прошёл, а задача не сдана; late — сдана после срока.
    cells: { status: JournalCellStatus; attempts: number; passed_at?: string; overdue?: boolean; late?: boolean }[];
  }[];
  task_count: number;
  max_points: number;
}

// GroupAnalytics — GET /groups/{id}/analytics: задачи в порядке курса,
// воронка уроков, hardest — id задач «где застревают», самые проблемные
// первыми. Проценты — от числа участников, считает сервер.
export interface GroupAnalytics {
  group: GroupJournal["group"];
  course_title: string;
  members: number;
  tasks: {
    task_id: number;
    title: string;
    lesson_title: string;
    points: number;
    solved: number;
    solved_pct: number;
    attempted: number;
    in_review: number;
    stuck: number;
    median_attempts?: number;
    median_solve_seconds?: number;
  }[];
  // due_at — срок урока в потоке; overdue — сколько участников не закрыли урок к сроку.
  lessons: { lesson_id: number; title: string; completed: number; completed_pct: number; due_at?: string; overdue?: number }[];
  hardest: number[];
}

// GroupSchedule — GET /groups/{id}/schedule: все опубликованные уроки курса в порядке
// курса с датами открытия и сроками там, где они заданы (null — не задано).
export interface GroupSchedule {
  group: GroupJournal["group"];
  lessons: { lesson_id: number; title: string; opens_at: string | null; due_at: string | null }[];
}
