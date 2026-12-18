export type ActivityKind = "submission_passed" | "duel_played" | "lesson_closed" | "rank_increased";

export interface ActivityEntry {
  id: number;
  kind: ActivityKind;
  title: string;
  gain: string;
  occurred_at: string;
}

// Точка индикатора в ленте — роль цвета зависит от вида события (см.
// CLAUDE.md, "Цвета: роли, а не палитра"): sostояние дуэли — state (событие
// с исходом), рост/прогресс — brand, "закрыт урок" — тоже brand
// (структурный прогресс, не состояние).
export const activityTone: Record<ActivityKind, "brand" | "state"> = {
  submission_passed: "brand",
  lesson_closed: "brand",
  rank_increased: "brand",
  duel_played: "state",
};

// ActivityCalendar — GET /users/{id}/activity/calendar: весь выбранный год,
// выровненный по полным неделям с понедельника. Будущие дни текущего года
// приходят пустыми; level 0–4 и серии считает сервер.
export interface ActivityCalendar {
  year: number;
  days: { date: string; count: number; level: number }[];
  total: number;
  current_streak: number;
  longest_streak: number;
}
