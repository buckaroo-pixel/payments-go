import { StackyThreadView } from "@/views/stacky";

export default async function Page({ params }: PageProps<"/stacky/[threadId]">) {
  const { threadId } = await params;
  return <StackyThreadView threadId={threadId} />;
}
