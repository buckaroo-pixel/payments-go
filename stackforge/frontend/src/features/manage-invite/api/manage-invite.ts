"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";

export interface InviteFormState {
  error?: string;
  // Путь до страницы редемпшена (без origin — собирается на клиенте из
  // window.location, см. GenerateInviteLinkButton) и срок годности —
  // только у только что созданной ссылки, токен из GET /invites не
  // возвращается, это write-once секрет.
  link?: string;
  expiresAt?: string;
}

// Ответ core-api на создание приглашения — сырой token отдаётся только
// здесь, в отличие от списочного GET /courses/{id}/invites.
interface CreateInviteResponse {
  id: number;
  course_id: number;
  email: string | null;
  token: string;
  expires_at: string;
  redeemed_at: string | null;
  created_at: string;
}

export async function inviteByEmail(
  courseId: number,
  _prevState: InviteFormState,
  formData: FormData,
): Promise<InviteFormState> {
  const email = String(formData.get("email") ?? "").trim();
  if (!email) {
    return { error: "укажите email" };
  }

  const session = await requireSession();
  try {
    await coreApiFetch(`/courses/${courseId}/invites`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { email },
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось отправить приглашение" };
  }
  revalidatePath(`/courses/${courseId}/roster`);
  return {};
}

export async function createInviteLink(
  courseId: number,
  _prevState: InviteFormState,
  formData: FormData,
): Promise<InviteFormState> {
  // Многоразовая ссылка: срок в днях (до 30) и необязательный лимит записей.
  const days = Number(formData.get("ttl_days") ?? 7);
  const rawMax = String(formData.get("max_uses") ?? "").trim();
  const maxUses = rawMax === "" ? null : Number(rawMax);
  if (!Number.isInteger(days) || days < 1 || days > 30) return { error: "срок — от 1 до 30 дней" };
  if (maxUses !== null && (!Number.isInteger(maxUses) || maxUses < 1 || maxUses > 10000)) {
    return { error: "лимит записей — целое число от 1 до 10000" };
  }
  const session = await requireSession();
  let invite: CreateInviteResponse;
  try {
    invite = await coreApiFetch<CreateInviteResponse>(`/courses/${courseId}/invites`, {
      method: "POST",
      accessToken: session.accessToken,
      body: { multi_use: true, ttl_hours: days * 24, max_uses: maxUses },
    });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось создать ссылку-приглашение" };
  }
  revalidatePath(`/courses/${courseId}/roster`);
  return { link: `/invite/${invite.token}`, expiresAt: invite.expires_at };
}

// Без редиректа — отзыв в списке приглашений на странице ростера, а не
// отдельная форма-действие (тот же паттерн, что deleteTestCase).
export async function revokeInvite(inviteId: number, courseId: number): Promise<void> {
  const session = await requireSession();
  await coreApiFetch(`/invites/${inviteId}`, { method: "DELETE", accessToken: session.accessToken });
  revalidatePath(`/courses/${courseId}/roster`);
}
