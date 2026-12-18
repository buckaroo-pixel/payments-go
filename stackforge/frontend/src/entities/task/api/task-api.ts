import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { CatalogFilter, CatalogSort, CatalogTag, MissionsPage, SimilarTask, Task, TaskType, TestCase } from "../model/types";
import { catalogQuery } from "../model/catalog";
import type { Language } from "../model/judge0-languages";

export function listTasksByCourse(accessToken: string, courseId: string | number) {
  return coreApiFetch<Task[]>(`/courses/${courseId}/tasks`, { accessToken });
}

// listMissions — страница каталога "Миссий" (задачи вне курсов). Фильтры
// (все через И), порядок и окно считает сервер; без sort — по дате
// создания (каталог мастерской). cursor — непрозрачный, из next_cursor
// прошлой страницы.
export function listMissions(
  accessToken: string,
  params: CatalogFilter & { sort?: CatalogSort; cursor?: string; limit?: number } = {},
) {
  return coreApiFetch<MissionsPage>(`/tasks`, {
    accessToken,
    query: { ...catalogQuery(params, params.sort), cursor: params.cursor, limit: params.limit },
  });
}

// listDuelTasks — задачи для окна вызова на дуэль вне курса (профиль,
// лидерборд): нерешённые зрителем миссии додзё в порядке «по твоему
// уровню» — отбор и порядок считает каталог на сервере. Миссии вне курса
// всегда с автопроверкой, поэтому любая годится для гонки.
export async function listDuelTasks(accessToken: string): Promise<Task[]> {
  const page = await listMissions(accessToken, { status: "unsolved", sort: "level", limit: 50 });
  return page.items;
}

// listCatalogTags — чипы фильтра каталога: теги видимых миссий (с веткой —
// только её миссий), частые первыми.
export function listCatalogTags(accessToken: string, branch?: TaskType) {
  return coreApiFetch<CatalogTag[]>(`/tasks/tags`, { accessToken, query: { branch } });
}

// getSelfDuelPool — кандидаты карточки «Задача на вырост»: нерешённые
// миссии на ступень выше из самой слабой ветки (пул считает сервер).
export function getSelfDuelPool(accessToken: string) {
  return coreApiFetch<Task[]>(`/me/self-duel-pool`, { accessToken });
}

export function getTask(accessToken: string, taskId: string | number) {
  return coreApiFetch<Task>(`/tasks/${taskId}`, { accessToken });
}

export function listTestCases(accessToken: string, taskId: string | number) {
  return coreApiFetch<TestCase[]>(`/tasks/${taskId}/test-cases`, { accessToken });
}

// listSimilarTasks — блок «Похожие» на странице задачи: та же ветка, общий
// тег или тир рядом, только видимые пользователю (решает сервер).
export function listSimilarTasks(accessToken: string, taskId: string | number) {
  return coreApiFetch<SimilarTask[]>(`/tasks/${taskId}/similar`, { accessToken });
}

// listTaskLanguages — языки, на которых можно прислать решение задачи
// (у песочницы — []).
export function listTaskLanguages(accessToken: string, taskId: string | number) {
  return coreApiFetch<Language[]>(`/tasks/${taskId}/languages`, { accessToken });
}
