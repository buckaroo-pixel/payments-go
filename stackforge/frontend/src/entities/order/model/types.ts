// Order — заказ покупателя (GET /courses/{id}/order): оплата платного курса.
export type OrderStatus = "pending" | "paid" | "failed" | "canceled";

export interface Order {
  id: number;
  course_id: number;
  amount_rub: number;
  status: OrderStatus;
  // checkout_url — страница оплаты у провайдера, пока заказ открыт.
  checkout_url?: string;
  paid_at?: string;
}

export const ORDER_STATUSES: OrderStatus[] = ["pending", "paid", "failed", "canceled"];

export const orderStatusLabel: Record<OrderStatus, string> = {
  pending: "ждёт оплаты",
  paid: "оплачен",
  failed: "отказ",
  canceled: "отменён",
};

// AdminOrder — заказ на экране администратора (GET /admin/orders): покупатель и курс подписаны.
export interface AdminOrder {
  id: number;
  status: OrderStatus;
  amount_rub: number;
  provider: string;
  provider_ref?: string;
  course_id: number;
  course_title: string;
  // Нет user_id — аккаунт покупателя удалён.
  user_id?: number;
  nickname?: string;
  name?: string;
  email?: string;
  created_at: string;
  paid_at?: string;
  can_confirm: boolean;
  can_cancel: boolean;
}

export interface OrderStat {
  count: number;
  amount_rub: number;
}

export interface AdminOrdersPage {
  items: AdminOrder[];
  limit: number;
  next_cursor?: number;
  total_count: number;
  // Заказы и выручка по статусам за всё время — не зависят от фильтра.
  summary: Record<OrderStatus, OrderStat>;
}
