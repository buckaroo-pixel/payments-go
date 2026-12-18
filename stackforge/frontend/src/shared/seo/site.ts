// Общие данные сайта для SEO: адрес, название, описание. Адрес берётся из
// NEXTAUTH_URL — это и есть публичный адрес фронтенда (его же знает Auth.js), а
// заводить вторую переменную с тем же смыслом незачем. Читается на запросе, не
// на сборке: страницы, зависящие от адреса, динамические (в образе при сборке
// адреса ещё нет).

export const SITE_NAME = "StackForge";

// Описание платформы — одно на лендинг, мета-теги, JSON-LD и OG-картинку, чтобы
// формулировки не расходились.
export const SITE_TAGLINE = "LMS для вузов: уроки с автопроверкой кода и SSH-песочницы в браузере";
export const SITE_DESCRIPTION =
  "LMS для вузов: уроки с автопроверкой кода и SSH-песочницы в браузере. Курс собираем по вашим материалам, вуз ведёт поток и видит прогресс каждого студента.";

export function siteUrl(): URL {
  const raw = process.env.NEXTAUTH_URL?.trim() || "http://localhost:3000";
  try {
    return new URL(raw);
  } catch {
    return new URL("http://localhost:3000");
  }
}

// absoluteUrl — абсолютный адрес страницы сайта по пути ("/catalog" → "https://…/catalog").
export function absoluteUrl(path = "/"): string {
  return new URL(path, siteUrl()).toString();
}
