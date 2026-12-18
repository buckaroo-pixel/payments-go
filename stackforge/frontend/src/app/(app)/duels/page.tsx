import { DuelsView } from "@/views/duels";

export default async function Page({ searchParams }: PageProps<"/duels">) {
  const { cursor } = await searchParams;
  return <DuelsView cursor={typeof cursor === "string" ? cursor : undefined} />;
}
