"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { ReviewPage } from "@/entities/review";

export interface ReviewFormState {
  error?: string;
  saved?: boolean;
}

// rateCourse — оставить или поправить свой отзыв (PUT /courses/{id}/review). Это
// итоговое состояние: повторная отправка правит тот же отзыв.
export async function rateCourse(courseId: number, rating: number, body: string): Promise<ReviewFormState> {
  if (!Number.isInteger(rating) || rating < 1 || rating > 5) return { error: "поставьте оценку от 1 до 5" };
  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}/review`, { method: "PUT", accessToken: session.accessToken, body: { rating, body: body.trim() } });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось сохранить отзыв" };
  }
  revalidatePath(`/courses/${courseId}`);
  revalidatePath("/courses");
  return { saved: true };
}

// removeMyReview — удалить свой отзыв (DELETE /courses/{id}/review).
export async function removeMyReview(courseId: number): Promise<ReviewFormState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}/review`, { method: "DELETE", accessToken: session.accessToken });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось удалить отзыв" };
  }
  revalidatePath(`/courses/${courseId}`);
  revalidatePath("/courses");
  return {};
}

// removeReviewAsAdmin — модерация: админ удаляет отзыв другого пользователя.
export async function removeReviewAsAdmin(courseId: number, userId: number): Promise<ReviewFormState> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}/reviews/${userId}`, { method: "DELETE", accessToken: session.accessToken });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось удалить отзыв" };
  }
  revalidatePath(`/courses/${courseId}`);
  revalidatePath("/courses");
  return {};
}

// loadMoreReviews — следующая страница отзывов (кнопка «Показать ещё»).
export async function loadMoreReviews(courseId: number, cursor: number): Promise<ReviewPage> {
  const session = await requireSession();
  return coreApiFetch<ReviewPage>(`/courses/${courseId}/reviews`, { accessToken: session.accessToken, query: { cursor } });
}
