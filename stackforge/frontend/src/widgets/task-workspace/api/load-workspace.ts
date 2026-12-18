import "server-only";
import { getMe } from "@/entities/user";
import { listSimilarTasks, listTaskLanguages, listTestCases } from "@/entities/task";
import type { Task } from "@/entities/task";
import { listComments } from "@/entities/comment";
import { getLatestSubmissionForTask, listMyPassedSubmissionsForTask, listMyTaskAttempts } from "@/entities/submission";
import type { TaskWorkspaceProps } from "../ui/TaskWorkspace";

export type TaskWorkspaceData = Pick<
  TaskWorkspaceProps,
  | "testCases"
  | "languages"
  | "latestSubmission"
  | "attempts"
  | "attemptsTotal"
  | "comments"
  | "passedSubmissions"
  | "similar"
  | "currentUserId"
>;

/**
 * Серверные данные рабочего места задачи — одним параллельным заходом, общие
 * для страницы задачи и шага «Задача» урока: первая страница обсуждения,
 * свои зачтённые сдачи и попытки, последняя сдача, открытые тест-кейсы и
 * языки (только code_judge). «Похожие» — только если их показывают
 * (`withSimilar`; у урока их нет).
 */
export async function loadTaskWorkspace(
  accessToken: string,
  task: Pick<Task, "id" | "type">,
  { withSimilar }: { withSimilar: boolean },
): Promise<TaskWorkspaceData> {
  const isCode = task.type === "code_judge";
  const [comments, passedSubmissions, me, testCases, latestSubmission, attempts, similar, languages] = await Promise.all([
    listComments(accessToken, task.id),
    listMyPassedSubmissionsForTask(accessToken, task.id),
    getMe(accessToken),
    isCode ? listTestCases(accessToken, task.id) : [],
    getLatestSubmissionForTask(accessToken, task.id),
    listMyTaskAttempts(accessToken, task.id),
    withSimilar ? listSimilarTasks(accessToken, task.id) : undefined,
    isCode ? listTaskLanguages(accessToken, task.id) : [],
  ]);
  return {
    comments,
    passedSubmissions: passedSubmissions ?? [],
    currentUserId: me.id,
    testCases,
    latestSubmission,
    attempts: attempts.items ?? [],
    attemptsTotal: attempts.total_count,
    similar,
    languages,
  };
}
