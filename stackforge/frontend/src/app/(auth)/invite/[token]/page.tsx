import { RedeemInviteView } from "@/views/redeem-invite";

export default async function Page({ params }: PageProps<"/invite/[token]">) {
  const { token } = await params;
  return <RedeemInviteView token={token} />;
}
