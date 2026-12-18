import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { CourseRequest, CourseRequestState } from "../model/types";

interface ListOptions {
  state?: CourseRequestState;
  cursor?: string;
  limit?: number;
}

// Страница заявок потока, свежие сверху.
export function listGroupCourseRequests(accessToken: string, groupId: string | number, { state, cursor, limit }: ListOptions = {}) {
  return coreApiFetch<Page<CourseRequest>>(`/groups/${groupId}/course-requests`, { accessToken, query: { state, cursor, limit } });
}

// Страница заявок всех потоков (admin), свежие сверху.
export function listAdminCourseRequests(accessToken: string, { state, cursor, limit }: ListOptions = {}) {
  return coreApiFetch<Page<CourseRequest>>("/admin/course-requests", { accessToken, query: { state, cursor, limit } });
}
