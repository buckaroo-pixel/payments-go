import "server-only";
import { coreApiFetch } from "@/shared/api";
import type { AdminOrdersPage, Order, OrderStatus } from "../model/types";

// getPaymentsEnabled — подключён ли приём оплаты (GET /payments/status). Без
// провайдера платный курс открывает администратор.
export async function getPaymentsEnabled(accessToken: string): Promise<boolean> {
  const res = await coreApiFetch<{ enabled: boolean }>("/payments/status", { accessToken });
  return res.enabled;
}

// getMyOrder — последний заказ пользователя по курсу; null, если покупки не было
// (core-api отвечает 204).
export async function getMyOrder(accessToken: string, courseId: string | number): Promise<Order | null> {
  const order = await coreApiFetch<Order | undefined>(`/courses/${courseId}/order`, { accessToken });
  return order ?? null;
}

// listAdminOrders — страница заказов для администратора, новые сверху. q — номер заказа,
// ник или почта покупателя.
export function listAdminOrders(accessToken: string, query: { status?: OrderStatus; q?: string; cursor?: string } = {}) {
  return coreApiFetch<AdminOrdersPage>("/admin/orders", { accessToken, query });
}
