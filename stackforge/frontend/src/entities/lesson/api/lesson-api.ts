import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { LessonDetail, LessonsByCourse } from "../model/types";

export function listLessonsByCourse(accessToken: string, courseId: string | number) {
  return coreApiFetch<LessonsByCourse>(`/courses/${courseId}/lessons`, { accessToken });
}

export function getLesson(accessToken: string, lessonId: string | number) {
  return coreApiFetch<LessonDetail>(`/lessons/${lessonId}`, { accessToken });
}
