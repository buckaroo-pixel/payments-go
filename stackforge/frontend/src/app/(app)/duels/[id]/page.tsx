import { DuelRoomView } from "@/views/duel-room";

export default async function Page({ params }: PageProps<"/duels/[id]">) {
  const { id } = await params;
  return <DuelRoomView duelId={id} />;
}
