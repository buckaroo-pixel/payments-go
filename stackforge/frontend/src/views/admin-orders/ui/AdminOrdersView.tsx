import { requireSession } from "@/shared/session";
import { ORDER_STATUSES, listAdminOrders, type OrderStatus } from "@/entities/order";
import { OrdersTable } from "@/widgets/orders-table";
import { PageContainer } from "@/shared/ui";

// «Заказы» (admin): покупки платформенных курсов — статусы, выручка, ручное подтверждение.
export async function AdminOrdersView({ status, q, cursor }: { status?: string; q?: string; cursor?: string }) {
  const session = await requireSession();
  const filter = ORDER_STATUSES.includes(status as OrderStatus) ? (status as OrderStatus) : "";
  const query = (q ?? "").trim().slice(0, 100);
  const orders = await listAdminOrders(session.accessToken, { status: filter || undefined, q: query || undefined, cursor });
  return (
    <PageContainer>
      <OrdersTable orders={orders} status={filter} q={query} />
    </PageContainer>
  );
}
