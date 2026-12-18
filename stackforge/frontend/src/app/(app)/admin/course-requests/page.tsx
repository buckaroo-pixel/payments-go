import { AdminCourseRequestsView } from "@/views/admin-course-requests";

export default async function Page({ searchParams }: PageProps<"/admin/course-requests">) {
  const { state, cursor } = await searchParams;
  return (
    <AdminCourseRequestsView
      state={typeof state === "string" ? state : undefined}
      cursor={typeof cursor === "string" ? cursor : undefined}
    />
  );
}
