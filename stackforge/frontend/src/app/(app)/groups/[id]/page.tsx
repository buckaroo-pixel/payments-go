import { parseRosterView } from "@/entities/group";
import { GroupDetailView } from "@/views/group-detail";

export default async function Page({ params, searchParams }: PageProps<"/groups/[id]">) {
  const { id } = await params;
  const { queue_cursor, requests_cursor, q, status, sort } = await searchParams;
  return (
    <GroupDetailView
      groupId={id}
      queueCursor={typeof queue_cursor === "string" ? queue_cursor : undefined}
      requestsCursor={typeof requests_cursor === "string" ? requests_cursor : undefined}
      rosterView={parseRosterView({ q, status, sort })}
    />
  );
}
