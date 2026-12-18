import { VerifyEmailView } from "@/views/verify-email";

export default async function Page({ searchParams }: PageProps<"/verify-email">) {
  const { token } = await searchParams;
  return <VerifyEmailView token={typeof token === "string" ? token : undefined} />;
}
