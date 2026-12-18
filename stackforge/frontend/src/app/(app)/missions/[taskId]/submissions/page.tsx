import { TaskSubmissionsView } from "@/views/task-submissions";

export default async function Page({ params, searchParams }: PageProps<"/missions/[taskId]/submissions">) {
  const { taskId } = await params;
  const { student } = await searchParams;
  return <TaskSubmissionsView taskId={taskId} studentId={typeof student === "string" ? student : undefined} />;
}
