import { AdminAuditLogView } from "@/views/admin-audit-log";

export default async function Page({ searchParams }: PageProps<"/admin/audit-log">) {
  const { section, cursor } = await searchParams;
  return (
    <AdminAuditLogView
      section={typeof section === "string" ? section : undefined}
      cursor={typeof cursor === "string" ? cursor : undefined}
    />
  );
}
