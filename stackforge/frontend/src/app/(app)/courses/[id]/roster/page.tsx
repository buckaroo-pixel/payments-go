import { CourseRosterView } from "@/views/course-roster";

export default async function Page({
  params,
  searchParams,
}: PageProps<"/courses/[id]/roster">) {
  const { id } = await params;
  const { cursor, invites, invites_cursor } = await searchParams;
  return (
    <CourseRosterView
      courseId={id}
      cursor={typeof cursor === "string" ? cursor : undefined}
      inviteFilter={invites === "all" ? "all" : "pending"}
      invitesCursor={typeof invites_cursor === "string" ? invites_cursor : undefined}
    />
  );
}
