import { notFound, redirect } from "next/navigation";
import { requireSession } from "@/shared/session";
import { getCourse } from "@/entities/course";
import { getMyOrder } from "@/entities/order";
import { DevCheckout } from "@/features/buy-course";
import { PageContainer } from "@/shared/ui";

export default async function Page({ searchParams }: PageProps<"/pay/dev">) {
  const { order, course } = await searchParams;
  if (typeof course !== "string" || !/^\d+$/.test(course) || typeof order !== "string") notFound();
  const { accessToken } = await requireSession();
  const current = await getMyOrder(accessToken, course);
  if (!current || String(current.id) !== order) notFound();
  if (current.status !== "pending") redirect("/courses/" + course);
  if (!current.checkout_url || new URL(current.checkout_url, "http://localhost").pathname !== "/pay/dev") notFound();
  const details = await getCourse(accessToken, course);
  return (
    <PageContainer>
      <DevCheckout order={current} title={details.title} paymentOrigin={process.env.CHECKOUT_PUBLIC_ORIGIN} />
    </PageContainer>
  );
}
