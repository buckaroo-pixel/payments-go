import { getPublicCourse, formatPrice } from "@/entities/course";
import { OG_CONTENT_TYPE, OG_SIZE, renderOg } from "@/shared/seo/og";

// Картинка страницы курса: название, цена и оценка — для карточки при
// публикации ссылки на курс.
export const alt = "Курс на StackForge";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default async function Image({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const course = await getPublicCourse(slug);
  if (!course) {
    return renderOg({ eyebrow: "Курсы", title: "Курсы для самостоятельного обучения", footer: "stackforge" });
  }
  const parts = [formatPrice(course.price_rub), `${course.lessons_count} уроков · ${course.tasks_count} задач`];
  if (course.rating_count) parts.push(`рейтинг ${course.rating_average?.toLocaleString("ru-RU")} (${course.rating_count})`);
  return renderOg({
    eyebrow: course.type === "ssh_sandbox" ? "SSH-песочница" : "Автопроверка кода",
    title: course.title,
    subtitle: course.highlights[0],
    footer: parts.join("   ·   "),
  });
}
