import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { EnrollmentView, RosterEntry } from "../model/types";

export function listMyEnrollments(accessToken: string) {
  return coreApiFetch<EnrollmentView[]>("/me/enrollments", { accessToken });
}

export function listCourseRoster(
  accessToken: string,
  courseId: string | number,
  cursor?: string,
  limit?: number,
) {
  return coreApiFetch<Page<RosterEntry>>(`/courses/${courseId}/enrollments`, {
    accessToken,
    query: { cursor, limit },
  });
}
