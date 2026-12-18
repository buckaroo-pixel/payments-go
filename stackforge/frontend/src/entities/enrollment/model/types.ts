import type { CourseType } from "@/entities/course";

export interface EnrollmentView {
  id: number;
  course_id: number;
  course_slug: string;
  course_title: string;
  course_type: CourseType;
  progress: number;
  // completed_at — когда курс пройден (прогресс впервые достиг 100); null — ещё нет.
  completed_at: string | null;
  enrolled_at: string;
  updated_at: string;
}

export interface RosterEntry {
  id: number;
  user_id: number;
  email: string;
  display_name: string;
  progress: number;
  enrolled_at: string;
  updated_at: string;
}
