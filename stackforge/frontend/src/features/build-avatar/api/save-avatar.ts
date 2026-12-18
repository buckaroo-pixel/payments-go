"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import type { AvatarChoice } from "@/entities/avatar";

// PUT /me/avatar — итоговый выбор из конструктора; сервер проверяет его по
// каталогу (все варианты есть, пара фон/шлем не запрещена), повтор ничего не
// меняет. Каркас (сайдбар) перечитывает /me — там новый код аватара.
export async function saveAvatar(choice: AvatarChoice): Promise<{ error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch("/me/avatar", { method: "PUT", accessToken: session.accessToken, body: choice });
    revalidatePath("/", "layout");
    return {};
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось сохранить аватар" };
  }
}
