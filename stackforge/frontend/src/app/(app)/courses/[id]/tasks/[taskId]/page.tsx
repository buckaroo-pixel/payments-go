import { TaskDetailView } from "@/views/task-detail";

export default async function Page({
  params,
}: PageProps<"/courses/[id]/tasks/[taskId]">) {
  const { id, taskId } = await params;
  return <TaskDetailView courseId={id} taskId={taskId} />;
}
