import { OpsView } from "@/views/ops";

export default async function Page({ searchParams }: PageProps<"/admin">) {
  const { requests_cursor, groups_cursor } = await searchParams;
  return (
    <OpsView
      requestsCursor={typeof requests_cursor === "string" ? requests_cursor : undefined}
      groupsCursor={typeof groups_cursor === "string" ? groups_cursor : undefined}
    />
  );
}
