import "server-only";
import { coreApiFetch } from "@/shared/api";
import { CoreApiError } from "@/shared/api";
import type { AdminCourseOverview, Course, CourseCatalogItem, PublicCourse, PublicCourseDetail } from "../model/types";

export function listCourses(accessToken: string) {
  return coreApiFetch<Course[]>("/courses", { accessToken });
}

export function listCourseCatalog(accessToken: string) {
  return coreApiFetch<CourseCatalogItem[]>("/courses/catalog", { accessToken });
}

export function getCourse(accessToken: string, courseId: string | number) {
  return coreApiFetch<Course>(`/courses/${courseId}`, { accessToken });
}

export function getAdminCoursesOverview(accessToken: string) {
  return coreApiFetch<AdminCourseOverview[]>("/admin/courses-overview", { accessToken });
}

// Публичная витрина — без токена; core-api кэширует ответ на минуту, Next — тоже.
export function listPublicCourses() {
  return coreApiFetch<PublicCourse[]>("/public/courses", { revalidate: 60 });
}

// getPublicCourse — курс по slug; null, если его нет в витрине (не платформенный,
// черновик, архив).
export async function getPublicCourse(slug: string): Promise<PublicCourseDetail | null> {
  try {
    return await coreApiFetch<PublicCourseDetail>(`/public/courses/${encodeURIComponent(slug)}`, { revalidate: 60 });
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) return null;
    throw err;
  }
}
