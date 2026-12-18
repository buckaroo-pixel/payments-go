import { ConfirmEmailChangeView } from "@/views/confirm-email-change";

export default async function Page({ searchParams }: PageProps<"/confirm-email-change">) {
  const { token } = await searchParams;
  return <ConfirmEmailChangeView token={typeof token === "string" ? token : undefined} />;
}
