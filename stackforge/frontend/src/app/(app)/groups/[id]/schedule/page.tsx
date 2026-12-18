import { GroupScheduleView } from "@/views/group-schedule";

export default async function Page({ params }: PageProps<"/groups/[id]/schedule">) {
  const { id } = await params;
  return <GroupScheduleView groupId={id} />;
}
