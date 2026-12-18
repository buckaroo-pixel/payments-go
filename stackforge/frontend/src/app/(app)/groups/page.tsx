import { GroupsView } from "@/views/groups";

export default async function Page({ searchParams }: PageProps<"/groups">) {
  const { cursor, q, course_id } = await searchParams;
  const str = (v: unknown) => (typeof v === "string" ? v : undefined);
  return <GroupsView cursor={str(cursor)} q={str(q)} courseId={str(course_id)} />;
}
