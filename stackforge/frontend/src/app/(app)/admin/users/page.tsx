import { AdminUsersView } from "@/views/admin-users";

export default async function Page({ searchParams }: PageProps<"/admin/users">) {
  const { q, role, status, sort, cursor } = await searchParams;
  const str = (v: string | string[] | undefined) => (typeof v === "string" ? v : undefined);
  return <AdminUsersView q={str(q)} role={str(role)} status={str(status)} sort={str(sort)} cursor={str(cursor)} />;
}
