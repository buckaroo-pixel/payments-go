import type { Metadata } from "next";
import { VerifyCertificateView } from "@/views/verify-certificate";

// Страница с именем человека: поисковикам не показываем.
export const metadata: Metadata = {
  title: { absolute: "Проверка сертификата — StackForge" },
  robots: { index: false, follow: false },
};

export default async function Page({ params }: PageProps<"/verify/[number]">) {
  const { number } = await params;
  return <VerifyCertificateView number={number} />;
}
