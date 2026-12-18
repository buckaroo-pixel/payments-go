import "server-only";
import { CoreApiError, coreApiFetch } from "@/shared/api";
import type { Certificate, PublicCertificate, ReviewPage } from "../model/types";

export function listReviews(accessToken: string, courseId: string | number, cursor?: number) {
  return coreApiFetch<ReviewPage>(`/courses/${courseId}/reviews`, { accessToken, query: { cursor } });
}

// getCertificate — сертификат текущего пользователя; null, если курс ещё не пройден
// (или это не платформенный курс).
export async function getCertificate(accessToken: string, courseId: string | number): Promise<Certificate | null> {
  try {
    return await coreApiFetch<Certificate>(`/courses/${courseId}/certificate`, { accessToken });
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) return null;
    throw err;
  }
}

// getPublicCertificate — проверка подлинности по номеру, без входа; null, если сертификата
// с таким номером нет (или код не подошёл — сервер на это отвечает одинаково). Не кэшируется:
// ответ содержит имя.
export async function getPublicCertificate(number: string): Promise<PublicCertificate | null> {
  try {
    return await coreApiFetch<PublicCertificate>(`/public/certificates/${encodeURIComponent(number)}`, { cache: "no-store" });
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) return null;
    throw err;
  }
}
