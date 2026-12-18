"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { Course } from "@/entities/course";

export interface CourseFormState {
  error?: string;
}

// offerFrom — аудитория и цена из полей формы. Цена — целые рубли; пустое поле
// и «0» — бесплатно. У вузовского курса цены нет.
function offerFrom(formData: FormData): { audience: string; price_rub: number } | { error: string } {
  const audience = String(formData.get("audience") ?? "university");
  const raw = String(formData.get("price_rub") ?? "").replace(/\s/g, "");
  const price = raw === "" ? 0 : Number(raw);
  if (!Number.isInteger(price) || price < 0) return { error: "цена — целое число рублей, от 0" };
  // Цена есть только у платформенного курса. В правке аудитории может не быть в
  // форме — тогда решает наличие поля цены.
  const platform = audience === "platform" || (!formData.has("audience") && formData.has("price_rub"));
  return { audience, price_rub: platform ? price : 0 };
}

// highlightsFrom — пункты хайлайтов из поля «по одному в строке».
function highlightsFrom(formData: FormData): string[] {
  return String(formData.get("highlights") ?? "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
}

export async function createCourse(_prevState: CourseFormState, formData: FormData): Promise<CourseFormState> {
  const slug = String(formData.get("slug") ?? "").trim();
  const title = String(formData.get("title") ?? "").trim();
  const description = String(formData.get("description") ?? "").trim();
  const type = String(formData.get("type") ?? "");
  if (!slug || !title || !type) {
    return { error: "заполните slug, название и тип" };
  }
  const offer = offerFrom(formData);
  if ("error" in offer) return offer;

  const session = await requireSession();
  let course: Course;
  try {
    course = await coreApiFetch<Course>("/courses", {
      method: "POST",
      accessToken: session.accessToken,
      body: { slug, title, description, highlights: highlightsFrom(formData), type, ...offer },
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось создать курс" };
  }
  revalidatePath("/admin/courses");
  revalidatePath("/admin");
  redirect(`/admin/courses/${course.id}`);
}

export async function updateCourse(courseId: number, _prevState: CourseFormState, formData: FormData): Promise<CourseFormState> {
  const title = String(formData.get("title") ?? "").trim();
  const description = String(formData.get("description") ?? "").trim();
  if (!title) {
    return { error: "название обязательно" };
  }

  // Аудитория приходит только у черновика (после публикации её не меняют), цена —
  // только у платформенного курса; чего нет в форме, то не отправляем.
  const offer: { audience?: string; price_rub?: number } = {};
  const audienceField = formData.get("audience");
  if (audienceField) offer.audience = String(audienceField);
  const priceField = formData.get("price_rub");
  if (priceField !== null || offer.audience === "university") {
    const parsed = offerFrom(formData);
    if ("error" in parsed) return parsed;
    offer.price_rub = parsed.price_rub;
  }

  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}`, {
      method: "PATCH",
      accessToken: session.accessToken,
      body: { title, description, highlights: highlightsFrom(formData), ...offer },
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось обновить курс" };
  }
  revalidatePath(`/admin/courses/${courseId}`);
  revalidatePath("/admin/courses");
  return {};
}

export async function deleteCourse(courseId: number) {
  const session = await requireSession();
  await coreApiFetch(`/courses/${courseId}`, { method: "DELETE", accessToken: session.accessToken });
  revalidatePath("/admin/courses");
  redirect("/admin/courses");
}

// Переходы состояния курса (см. Волна 2, Блок 2, backend
// coursescommand.Service.Publish/Archive/Unarchive) — один и тот же
// server-эндпоинт-паттерн для всех трёх, различается только путь.
async function transitionState(courseId: number, action: "publish" | "archive" | "unarchive"): Promise<CourseFormState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}/${action}`, { method: "POST", accessToken: session.accessToken });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось изменить состояние курса" };
  }
  revalidatePath(`/admin/courses/${courseId}`);
  revalidatePath("/admin/courses");
  return {};
}

export async function publishCourse(courseId: number, _prevState: CourseFormState): Promise<CourseFormState> {
  return transitionState(courseId, "publish");
}

export async function archiveCourse(courseId: number, _prevState: CourseFormState): Promise<CourseFormState> {
  return transitionState(courseId, "archive");
}

export async function unarchiveCourse(courseId: number, _prevState: CourseFormState): Promise<CourseFormState> {
  return transitionState(courseId, "unarchive");
}

interface DuplicateCourseResponse {
  course: Course;
  lessons_count: number;
  tasks_count: number;
  unverified_tasks: number;
}

export interface DuplicateCourseState {
  error?: string;
}

// duplicateCourse — копия курса целиком (POST /courses/{id}/duplicate): новый
// черновик с теми же уроками и задачами. Открывает копию; число задач, которым
// нужны контрольные прогоны заново, передаётся в адресе для подсказки.
export async function duplicateCourse(courseId: number): Promise<DuplicateCourseState> {
  const session = await requireSession();
  let res: DuplicateCourseResponse;
  try {
    res = await coreApiFetch<DuplicateCourseResponse>(`/courses/${courseId}/duplicate`, {
      method: "POST",
      accessToken: session.accessToken,
      body: {},
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось скопировать курс" };
  }
  revalidatePath("/admin/courses");
  redirect(`/admin/courses/${res.course.id}?copied=${res.unverified_tasks}`);
}

// enrollInCourse — запись на бесплатный платформенный курс одной кнопкой
// (POST /courses/{id}/enroll). Платный курс и курс вуза сервер не пустит —
// причина придёт текстом ошибки.
export async function enrollInCourse(courseId: number): Promise<CourseFormState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}/enroll`, { method: "POST", accessToken: session.accessToken });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось записаться на курс" };
  }
  revalidatePath("/courses");
  revalidatePath(`/courses/${courseId}`);
  redirect(`/courses/${courseId}`);
}

// grantCourseAccess — администратор записывает человека на курс по нику или
// почте (POST /admin/courses/{id}/access): для платного платформенного курса —
// после оплаты вне платформы.
export async function grantCourseAccess(
  courseId: number,
  _prev: CourseFormState,
  formData: FormData,
): Promise<CourseFormState & { granted?: string }> {
  const login = String(formData.get("login") ?? "").trim();
  if (!login) return { error: "укажите ник или почту" };
  const session = await requireSession();
  try {
    await coreApiFetch(`/admin/courses/${courseId}/access`, { method: "POST", accessToken: session.accessToken, body: { login } });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось выдать доступ" };
  }
  revalidatePath(`/admin/courses/${courseId}`);
  return { granted: login };
}

export interface BulkAccessState {
  error?: string;
  enrolled?: string[];
  notFound?: string[];
  failed?: string[];
}

// grantCourseAccessBulk — администратор записывает на курс список людей
// (POST /admin/courses/{id}/access/bulk): ники и почты через перевод строки,
// запятую или пробел. Ошибка по одному не останавливает остальных — ответ
// говорит, кого записали, кого не нашли и на ком сорвалось.
export async function grantCourseAccessBulk(
  courseId: number,
  _prev: BulkAccessState,
  formData: FormData,
): Promise<BulkAccessState> {
  const logins = String(formData.get("logins") ?? "")
    .split(/[\s,;]+/)
    .map((l) => l.trim())
    .filter(Boolean);
  if (logins.length === 0) return { error: "укажите хотя бы один ник или почту" };
  const session = await requireSession();
  try {
    const res = await coreApiFetch<{ enrolled: string[]; not_found: string[]; failed: string[] }>(
      `/admin/courses/${courseId}/access/bulk`,
      { method: "POST", accessToken: session.accessToken, body: { logins } },
    );
    revalidatePath(`/admin/courses/${courseId}`);
    return { enrolled: res.enrolled, notFound: res.not_found, failed: res.failed };
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось записать список" };
  }
}
