"use server";

import { redirect } from "next/navigation";
import { coreApiFetch } from "@/shared/api";
import { requireSession } from "@/shared/session";
import { getMyOrder, type Order } from "@/entities/order";

export interface BuyState {
  error?: string;
}

// purchaseCourse — оформить покупку платного курса и уйти на страницу оплаты
// провайдера (POST /courses/{id}/purchase). Повторное нажатие в течение получаса
// ведёт на ту же оплату. Запись на курс делает уведомление провайдера, а не эта кнопка.
export async function purchaseCourse(courseId: number): Promise<BuyState> {
  const session = await requireSession();
  let order: Order;
  try {
    order = await coreApiFetch<Order>(`/courses/${courseId}/purchase`, { method: "POST", accessToken: session.accessToken });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось оформить покупку" };
  }
  if (!order.checkout_url) return { error: "провайдер не вернул страницу оплаты — повторите позже" };
  const url = new URL(order.checkout_url, "http://localhost");
  if (url.pathname === "/pay/dev") {
    redirect(`/pay/dev?order=${order.id}&course=${courseId}`);
  }
  redirect(order.checkout_url);
}

export async function completeDevPayment(courseId: number, orderId: number, paymentId: string): Promise<BuyState> {
  const session = await requireSession();
  let order: Order;
  try {
    const current = await getMyOrder(session.accessToken, courseId);
    if (!current || current.id !== orderId || !/^[a-f0-9]{32}$/.test(paymentId)) {
      return {error: "Заказ не найден"};
    }
    const base = process.env.PAYMENTS_URL || "http://127.0.0.1:18310";
    const response = await fetch(base + "/api/payments/" + paymentId, {
      cache: "no-store", signal: AbortSignal.timeout(6000),
    });
    if (!response.ok) return {error: "Не удалось получить статус платежа"};
    const p = await response.json();
    if (p.status !== "succeeded" || p.gateway !== "mock" || p.currency !== "RUB" ||
        p.amount !== current.amount_rub * 100 || p.order_id !== "sf-" + orderId + "-" + current.amount_rub) {
      return {error: "Оплата этого заказа ещё не подтверждена"};
    }
    order = await coreApiFetch<Order>(`/payments/dev/orders/${orderId}/complete`, { method: "POST", accessToken: session.accessToken });
  } catch (err) {
    return { error: err instanceof Error ? err.message : "не удалось завершить тестовую оплату" };
  }
  return order.status === "paid" ? {} : {error: "Проверка платежа ещё идёт"};
}
