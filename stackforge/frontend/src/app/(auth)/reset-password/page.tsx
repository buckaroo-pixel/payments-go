import { ResetPasswordView } from "@/views/reset-password";

export default async function Page({ searchParams }: PageProps<"/reset-password">) {
  const { token } = await searchParams;
  return <ResetPasswordView token={typeof token === "string" ? token : undefined} />;
}
