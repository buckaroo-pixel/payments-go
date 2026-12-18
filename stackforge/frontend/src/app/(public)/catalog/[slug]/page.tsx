import type { Metadata } from "next";
import { getPublicCourse } from "@/entities/course";
import { markdownExcerpt } from "@/shared/lib";
import { PublicCourseView } from "@/views/public-catalog";

export async function generateMetadata({ params }: PageProps<"/catalog/[slug]">): Promise<Metadata> {
  const { slug } = await params;
  const course = await getPublicCourse(slug);
  if (!course) return { title: "Курс не найден — StackForge" };
  const title = `${course.title} — StackForge`;
  const description = markdownExcerpt(course.description || course.highlights.join(". "), 160);
  const url = `/catalog/${encodeURIComponent(course.slug)}`;
  return {
    title: { absolute: title },
    description,
    alternates: { canonical: url },
    // Картинку для соцсетей рисует соседний opengraph-image.tsx.
    openGraph: { type: "website", url, siteName: "StackForge", locale: "ru_RU", title, description },
    twitter: { card: "summary_large_image", title, description },
  };
}

export default async function Page({ params }: PageProps<"/catalog/[slug]">) {
  const { slug } = await params;
  return <PublicCourseView slug={slug} />;
}
