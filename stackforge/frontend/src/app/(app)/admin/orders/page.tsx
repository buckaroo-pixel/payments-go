import { AdminOrdersView } from "@/views/admin-orders";

export default async function Page({ searchParams }: PageProps<"/admin/orders">) {
  const { status, q, cursor } = await searchParams;
  const one = (v: string | string[] | undefined) => (typeof v === "string" ? v : undefined);
  return <AdminOrdersView status={one(status)} q={one(q)} cursor={one(cursor)} />;
}
