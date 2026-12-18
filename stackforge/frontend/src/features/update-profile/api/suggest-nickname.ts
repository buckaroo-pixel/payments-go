"use server";

import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";

// Свободный случайный никнейм для кнопки «Придумать»; null — не удалось.
export async function suggestNickname(): Promise<string | null> {
  const session = await requireSession();
  try {
    const res = await coreApiFetch<{ nickname: string }>("/me/nickname-suggestion", { accessToken: session.accessToken });
    return res.nickname;
  } catch {
    return null;
  }
}
