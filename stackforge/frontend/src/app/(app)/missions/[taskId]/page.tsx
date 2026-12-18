import { TaskDetailView } from "@/views/task-detail";

export default async function Page({ params }: PageProps<"/missions/[taskId]">) {
  const { taskId } = await params;
  return <TaskDetailView taskId={taskId} />;
}
