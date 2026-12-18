import { CourseDetailView } from "@/views/course-detail";

export default async function Page({ params, searchParams }: PageProps<"/courses/[id]">) {
  const { id } = await params;
  const { paid } = await searchParams;
  // ?paid=1 — покупатель вернулся со страницы оплаты.
  return <CourseDetailView courseId={id} justPaid={paid === "1"} />;
}
