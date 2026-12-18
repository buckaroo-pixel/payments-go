import "server-only";
import { coreApiFetch, type Page } from "@/shared/api";
import type { Submission, SubmissionStatus } from "../model/types";

export function listSubmissionsByTask(
  accessToken: string,
  taskId: string | number,
  options: { userId?: string | number; status?: SubmissionStatus; cursor?: string; limit?: number } = {},
) {
  return coreApiFetch<Page<Submission>>(`/tasks/${taskId}/submissions`, {
    accessToken,
    query: { user_id: options.userId, status: options.status, cursor: options.cursor, limit: options.limit },
  });
}

export function listMySubmissions(accessToken: string, cursor?: string) {
  return coreApiFetch<Page<Submission>>("/me/submissions", {
    accessToken,
    query: { cursor },
  });
}

// listMyPassedSubmissionsForTask — какими своими сабмитами по задаче можно
// подкрепить комментарий (см. entities/comment); список маленький, без
// пагинации.
export function listMyPassedSubmissionsForTask(accessToken: string, taskId: string | number) {
  return coreApiFetch<Submission[]>(`/tasks/${taskId}/submissions/mine`, { accessToken });
}

// getLatestSubmissionForTask — последний сабмит любого статуса (панель
// тестов/состояние "ждёт проверки" на экране урока), не только успешный —
// listMyPassedSubmissionsForTask сделан под другую задачу (комментарии).
// null, если сабмитов ещё не было.
export function getLatestSubmissionForTask(accessToken: string, taskId: string | number) {
  return coreApiFetch<Submission | null>(`/tasks/${taskId}/submissions/latest`, { accessToken });
}

// listMyTaskAttempts — свои попытки по задаче, от новых к старым (вкладка
// «Попытки» страницы задачи), любого статуса, включая пробные запуски.
export function listMyTaskAttempts(accessToken: string, taskId: string | number, limit = 50) {
  return coreApiFetch<Page<Submission>>(`/tasks/${taskId}/submissions/history`, { accessToken, query: { limit } });
}
