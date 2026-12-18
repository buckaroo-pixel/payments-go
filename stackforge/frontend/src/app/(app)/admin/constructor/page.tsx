import { ConstructorView } from "@/views/lesson-constructor";

export default async function Page({ searchParams }: PageProps<"/admin/constructor">) {
  const { courseId, lessonId } = await searchParams;
  return (
    <ConstructorView
      courseId={typeof courseId === "string" ? courseId : undefined}
      lessonId={typeof lessonId === "string" ? lessonId : undefined}
    />
  );
}
