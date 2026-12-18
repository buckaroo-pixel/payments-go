import { GroupAnalyticsView } from "@/views/group-analytics";

export default async function Page({ params }: PageProps<"/groups/[id]/analytics">) {
  const { id } = await params;
  return <GroupAnalyticsView groupId={id} />;
}
