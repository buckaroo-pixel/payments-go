import { OG_CONTENT_TYPE, OG_SIZE, renderOg } from "@/shared/seo/og";
import { SITE_NAME } from "@/shared/seo/site";

// Картинка по умолчанию для всех страниц сайта (лендинг и всё, где своей нет).
export const alt = `${SITE_NAME} — LMS для вузов с автопроверкой кода`;
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export default function Image() {
  return renderOg({
    eyebrow: "LMS для вузов",
    title: "Код проверяет машина. Инфраструктуру — тоже.",
    subtitle: "Автопроверка кода и SSH-песочницы в браузере. Курс собираем по вашим материалам.",
    footer: "автопроверка кода · SSH-песочницы · дуэли и ранги",
  });
}
