import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { auth } from "@/auth";
import { isUsableSession } from "@/shared/session";
import { AppShell } from "@/widgets/app-shell";
import { HOME_ROUTE, resolveRole } from "@/widgets/app-shell/model/nav";
import { DashboardView } from "@/views/dashboard";
import { LandingView } from "@/views/landing";
import { SITE_DESCRIPTION, SITE_NAME, SITE_TAGLINE } from "@/shared/seo/site";

// "/" — единственный маршрут, который решает и за лендинг, и за домашний
// экран студента (см. src/proxy.ts): не в (app) группе, потому что незалогиненному
// нужна публичная шапка лендинга, а не каркас с сайдбаром. У учителя и
// админа дом не "/" — уводим на их собственный (см. widgets/app-shell/model/nav).
// Метаданные лендинга — только гостю: вошедший на «/» видит свою Главную, ей
// нужен обычный заголовок и она не должна индексироваться как лендинг.
export async function generateMetadata(): Promise<Metadata> {
  const session = await auth();
  if (isUsableSession(session)) return { title: SITE_NAME, robots: { index: false, follow: false } };
  const title = `${SITE_NAME} — ${SITE_TAGLINE}`;
  return {
    title: { absolute: title },
    description: SITE_DESCRIPTION,
    alternates: { canonical: "/" },
    openGraph: { type: "website", url: "/", siteName: SITE_NAME, locale: "ru_RU", title, description: SITE_DESCRIPTION },
    twitter: { card: "summary_large_image", title, description: SITE_DESCRIPTION },
  };
}

export default async function Page() {
  const session = await auth();
  if (!isUsableSession(session)) {
    return <LandingView />;
  }
  const role = resolveRole(session);
  if (role !== "student") {
    redirect(HOME_ROUTE[role]);
  }
  return (
    <AppShell>
      <DashboardView />
    </AppShell>
  );
}
