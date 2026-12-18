import { UserProfileView } from "@/views/user-profile";

export default async function Page({ params, searchParams }: PageProps<"/users/[nickname]">) {
  const { nickname } = await params;
  const { year, day } = await searchParams;
  const parsedYear = typeof year === "string" ? Number(year) : undefined;
  return (
    <UserProfileView
      nickname={decodeURIComponent(nickname)}
      year={Number.isInteger(parsedYear) ? parsedYear : undefined}
      day={typeof day === "string" ? day : undefined}
    />
  );
}
