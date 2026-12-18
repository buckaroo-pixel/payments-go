// Review — отзыв студента о платформенном курсе (GET /courses/{id}/reviews).
export interface Review {
  id: number;
  user_id: number;
  // author_name — «Имя Фамилия»; пусто у аккаунтов без имени — тогда показывается ник.
  author_name: string;
  nickname: string;
  rating: number;
  body: string;
  // mine — отзыв текущего пользователя.
  mine: boolean;
  created_at: string;
  updated_at: string;
}

export interface ReviewSummary {
  count: number;
  // average — средняя оценка до десятых; 0, если отзывов нет.
  average: number;
}

export interface ReviewPage {
  items: Review[];
  limit: number;
  next_cursor?: number;
  total_count: number;
  summary: ReviewSummary;
  // mine — собственный отзыв; null, если не оставлял.
  mine: { rating: number; body: string } | null;
}

export const MAX_REVIEW_LENGTH = 2000;

// Certificate — итог прохождения платформенного курса (GET /courses/{id}/certificate).
export interface Certificate {
  number: string;
  // Публичная страница проверки подлинности; нет, если адрес сайта не задан.
  verify_url?: string;
  student_name: string;
  course_id: number;
  course_title: string;
  started_at: string;
  completed_at: string;
  days: number;
  lessons_count: number;
  tasks_count: number;
}

// PublicCertificate — что видит проверяющий (GET /public/certificates/{number}).
export interface PublicCertificate {
  number: string;
  student_name: string;
  course_title: string;
  completed_at: string;
}
