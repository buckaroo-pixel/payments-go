// lesson_opened / deadline_soon — напоминания по расписанию потока (воркер: урок
// открылся, срок сдачи меньше чем через сутки).
export type NotificationKind = "enrollment" | "grading" | "duel_challenge" | "duel_accepted" | "teacher_note" | "lesson_opened" | "deadline_soon";

export interface Notification {
  id: number;
  kind: NotificationKind;
  title: string;
  body: string;
  link?: string;
  read_at?: string;
  created_at: string;
}
