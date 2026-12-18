import { AdminCourseDetailView } from "@/views/admin-course-detail";

export default async function Page({ params, searchParams }: PageProps<"/admin/courses/[id]">) {
  const { id } = await params;
  const { copied } = await searchParams;
  const raw = Array.isArray(copied) ? copied[0] : copied;
  // ?copied=N — курс только что скопирован, N задач требуют контрольных прогонов.
  const copiedUnverified = raw !== undefined && /^\d+$/.test(raw) ? Number(raw) : null;
  return <AdminCourseDetailView courseId={id} copiedUnverified={copiedUnverified} />;
}
