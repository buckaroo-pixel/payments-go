import { LeaderboardView } from "@/views/leaderboard";

export default async function Page({ searchParams }: PageProps<"/leaderboard">) {
  const { scope, limit } = await searchParams;
  return (
    <LeaderboardView
      scope={typeof scope === "string" ? scope : undefined}
      limit={typeof limit === "string" ? limit : undefined}
    />
  );
}
