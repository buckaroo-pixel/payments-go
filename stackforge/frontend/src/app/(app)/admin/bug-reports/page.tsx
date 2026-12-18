import { AdminBugReportsView } from "@/views/admin-bug-reports";

export default async function Page({ searchParams }: PageProps<"/admin/bug-reports">) {
  const { state, cursor } = await searchParams;
  return (
    <AdminBugReportsView
      state={typeof state === "string" ? state : undefined}
      cursor={typeof cursor === "string" ? cursor : undefined}
    />
  );
}
