"use server";

import { revalidatePath } from "next/cache";
import { coreApiFetch, CoreApiError } from "@/shared/api";
import { requireSession } from "@/shared/session";

async function act(id: number, action: "confirm" | "cancel"): Promise<{ ok?: boolean; error?: string }> {
  const session = await requireSession();
  try {
    await coreApiFetch(`/admin/orders/${id}/${action}`, { method: "POST", accessToken: session.accessToken });
    revalidatePath("/admin/orders");
    return { ok: true };
  } catch (err) {
    revalidatePath("/admin/orders");
    return { error: err instanceof CoreApiError ? err.message : "Не удалось выполнить действие" };
  }
}

/** Подтвердить оплату вручную: покупатель записывается на курс. */
export async function confirmOrder(id: number): Promise<{ ok?: boolean; error?: string }> {
  return act(id, "confirm");
}

/** Отменить открытый заказ. */
export async function cancelOrder(id: number): Promise<{ ok?: boolean; error?: string }> {
  return act(id, "cancel");
}
