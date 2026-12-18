"use client";

import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { formatPrice } from "@/entities/course/model/types";
import type { AdminOrder } from "@/entities/order";
import { cancelOrder, confirmOrder } from "../api/manage-order";

// Действия администратора над заказом: подтвердить оплату, пришедшую мимо платформы
// (перевод, потерянный webhook), и отменить открытый заказ. Оба — с подтверждением:
// первое открывает покупателю курс, второе закрывает оплату.
export function OrderActions({ order }: { order: AdminOrder }) {
  if (!order.can_confirm && !order.can_cancel) return null;
  return (
    <div className="flex items-center gap-2">
      {order.can_confirm && (
        <ConfirmDialog
          trigger={
            <Button type="button" variant="outline" size="sm" className="h-8 font-mono text-[12px]">
              Оплата получена
            </Button>
          }
          title="Подтвердить оплату вручную?"
          description={`Заказ №${order.id} на ${formatPrice(order.amount_rub)} станет оплаченным, ${order.nickname ? `@${order.nickname}` : "покупатель"} получит доступ к курсу «${order.course_title}». Делайте это, только если деньги действительно получены.`}
          confirmLabel="Подтвердить оплату"
          pendingLabel="Подтверждаем…"
          destructive={false}
          onConfirm={async () => {
            const res = await confirmOrder(order.id);
            if (res.error) {
              toast.error(res.error);
              throw new Error(res.error);
            }
            toast.success("Оплата подтверждена, доступ выдан");
          }}
        />
      )}
      {order.can_cancel && (
        <ConfirmDialog
          trigger={
            <Button type="button" variant="ghost" size="sm" className="h-8 text-danger hover:text-danger">
              Отменить
            </Button>
          }
          title="Отменить заказ?"
          description={`Заказ №${order.id} будет закрыт. Если покупатель всё же оплатит по ссылке, подтвердите оплату вручную.`}
          confirmLabel="Отменить заказ"
          pendingLabel="Отменяем…"
          onConfirm={async () => {
            const res = await cancelOrder(order.id);
            if (res.error) {
              toast.error(res.error);
              throw new Error(res.error);
            }
            toast.success("Заказ отменён");
          }}
        />
      )}
    </div>
  );
}
