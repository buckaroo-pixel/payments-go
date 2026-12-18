import { AdminTaskDetailView } from "@/views/admin-task-detail";

export default async function Page({ params }: PageProps<"/admin/tasks/[id]">) {
  const { id } = await params;
  return <AdminTaskDetailView taskId={id} />;
}
