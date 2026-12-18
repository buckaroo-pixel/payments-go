import { AdminDemoRequestsView } from "@/views/admin-demo-requests";

export default async function Page({ searchParams }: PageProps<"/admin/demo-requests">) {
  const { state, cursor } = await searchParams;
  return (
    <AdminDemoRequestsView
      state={typeof state === "string" ? state : undefined}
      cursor={typeof cursor === "string" ? cursor : undefined}
    />
  );
}
