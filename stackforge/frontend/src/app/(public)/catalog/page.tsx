import type { Metadata } from "next";
import { PublicCatalogView } from "@/views/public-catalog";

const TITLE = "Курсы программирования и DevOps — StackForge";
const DESCRIPTION = "Курсы с автопроверкой кода и настоящими Linux-окружениями в браузере. Учитесь в своём темпе — без дедлайнов и расписания.";

export const metadata: Metadata = {
  title: { absolute: TITLE },
  description: DESCRIPTION,
  alternates: { canonical: "/catalog" },
  openGraph: { type: "website", url: "/catalog", siteName: "StackForge", locale: "ru_RU", title: TITLE, description: DESCRIPTION },
  twitter: { card: "summary_large_image", title: TITLE, description: DESCRIPTION },
};

// Витрина читает курсы из core-api, которого нет на этапе сборки образа, а адрес
// сайта в метаданных берётся из окружения контейнера — страница строится на
// запросе (данные при этом кэшируются на минуту, см. listPublicCourses).
export const dynamic = "force-dynamic";

export default function Page() {
  return <PublicCatalogView />;
}
