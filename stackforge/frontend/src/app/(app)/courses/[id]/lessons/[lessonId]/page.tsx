import { LessonDetailView } from "@/views/lesson-detail";

export default async function Page({ params, searchParams }: PageProps<"/courses/[id]/lessons/[lessonId]">) {
  const [{ id, lessonId }, { step }] = await Promise.all([params, searchParams]);
  return <LessonDetailView courseId={id} lessonId={lessonId} step={typeof step === "string" ? step : undefined} />;
}
