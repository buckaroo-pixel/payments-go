import { AdminUserDetailView } from "@/views/admin-user-detail";

export default async function Page({ params }: PageProps<"/admin/users/[id]">) {
  const { id } = await params;
  return <AdminUserDetailView id={id} />;
}
