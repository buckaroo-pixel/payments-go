import { MySubmissionsView } from "@/views/my-submissions";

export default async function Page({ searchParams }: PageProps<"/me/submissions">) {
  const { cursor } = await searchParams;
  return <MySubmissionsView cursor={typeof cursor === "string" ? cursor : undefined} />;
}
