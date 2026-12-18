import type { MetadataRoute } from "next";
import { listPublicCourses } from "@/entities/course";
import { absoluteUrl } from "@/shared/seo/site";

// core-api недоступен на сборке, а адрес сайта — из окружения: карта строится на запросе.
export const dynamic = "force-dynamic";

// Карта сайта: лендинг, витрина и страницы публичных курсов. Курсы берутся из
// публичного API; если он недоступен, карта всё равно отдаёт постоянные адреса,
// а не падает с ошибкой (робот перечитает позже).
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const entries: MetadataRoute.Sitemap = [
    { url: absoluteUrl("/"), changeFrequency: "weekly", priority: 1 },
    { url: absoluteUrl("/catalog"), changeFrequency: "daily", priority: 0.8 },
  ];
  try {
    const courses = await listPublicCourses();
    for (const c of courses) {
      entries.push({ url: absoluteUrl(`/catalog/${encodeURIComponent(c.slug)}`), changeFrequency: "weekly", priority: 0.7 });
    }
  } catch {
    // витрина недоступна — только постоянные адреса
  }
  return entries;
}
