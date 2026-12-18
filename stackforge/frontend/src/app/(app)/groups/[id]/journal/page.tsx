import { GroupJournalView } from "@/views/group-journal";

export default async function Page({ params }: PageProps<"/groups/[id]/journal">) {
  const { id } = await params;
  return <GroupJournalView groupId={id} />;
}
