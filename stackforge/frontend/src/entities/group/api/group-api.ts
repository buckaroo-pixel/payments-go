import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { Group, GroupAnalytics, GroupJournal, GroupSchedule, GroupSummary, GroupRosterEntry, PendingGroupSubmission } from "../model/types";

// Страница потоков в порядке заведения: свои (teacher) или все (admin,
// institution — фильтр по вузу). q — подстрока названия или вуза,
// courseId — только потоки курса; отбор делает сервер.
export function listGroups(
  accessToken: string,
  { institution, q, courseId, cursor }: { institution?: string; q?: string; courseId?: string; cursor?: string } = {},
) {
  return coreApiFetch<Page<Group>>("/groups", { accessToken, query: { institution, q, course_id: courseId, cursor } });
}

export function getGroup(accessToken: string, groupId: string | number) {
  return coreApiFetch<Group>(`/groups/${groupId}`, { accessToken });
}

export function getGroupSummary(accessToken: string, groupId: string | number) {
  return coreApiFetch<GroupSummary>(`/groups/${groupId}/summary`, { accessToken });
}

export function getGroupRoster(accessToken: string, groupId: string | number) {
  return coreApiFetch<GroupRosterEntry[]>(`/groups/${groupId}/roster`, { accessToken });
}

// Страница очереди ручной проверки потока, старые первыми.
export function getGroupReviewQueue(accessToken: string, groupId: string | number, cursor?: string) {
  return coreApiFetch<Page<PendingGroupSubmission>>(`/groups/${groupId}/review-queue`, { accessToken, query: { cursor } });
}

export function getGroupJournal(accessToken: string, groupId: string | number) {
  return coreApiFetch<GroupJournal>(`/groups/${groupId}/journal`, { accessToken });
}

export function getGroupAnalytics(accessToken: string, groupId: string | number) {
  return coreApiFetch<GroupAnalytics>(`/groups/${groupId}/analytics`, { accessToken });
}

export function getGroupSchedule(accessToken: string, groupId: string | number) {
  return coreApiFetch<GroupSchedule>(`/groups/${groupId}/schedule`, { accessToken });
}
