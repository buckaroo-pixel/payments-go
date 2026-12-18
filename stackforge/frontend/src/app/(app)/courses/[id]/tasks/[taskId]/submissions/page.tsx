import { TaskSubmissionsView } from "@/views/task-submissions";

export default async function Page({
  params,
  searchParams,
}: PageProps<"/courses/[id]/tasks/[taskId]/submissions">) {
  const { id, taskId } = await params;
  const { student } = await searchParams;
  return (
    <TaskSubmissionsView
      courseId={id}
      taskId={taskId}
      studentId={typeof student === "string" ? student : undefined}
    />
  );
}
