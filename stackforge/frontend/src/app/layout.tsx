import type { Metadata, Viewport } from "next";
import { ThemeProvider } from "./theme-provider";
import { Toaster } from "@/shared/ui/sonner";
import { RouteProgress } from "@/shared/ui/RouteProgress";
import { KeepFormOnError } from "@/shared/lib/keep-form";
import { OfflineBanner } from "@/shared/ui/OfflineBanner";
import { InputModality } from "@/shared/ui/InputModality";
import { TooltipProvider } from "@/shared/ui/tooltip";
import { SITE_DESCRIPTION, SITE_NAME, SITE_TAGLINE, siteUrl } from "@/shared/seo/site";
import "./globals.css";

// JetBrains Mono — уже фирменный шрифт логотипа,
// поэтому используем его и для кода/акцентов, а не только в SVG-логотипе.
// Liter — единственное начертание 400 (жирного не существует, см.
// globals.css, font-synthesis-weight: none) — осознанный выбор основного
// текста интерфейса, а не Inter/system-ui по умолчанию: иерархия строится
// размером и моноширинным жирным JetBrains Mono рядом, не весом текста.
import "./fonts.css";

// Метаданные по умолчанию для всех страниц; конкретные страницы переопределяют
// title/description/canonical. Адрес сайта берётся из окружения на запросе
// (см. shared/seo/site), поэтому generateMetadata, а не статичный объект.
export function generateMetadata(): Metadata {
  const verification: Metadata["verification"] = {};
  if (process.env.GOOGLE_SITE_VERIFICATION) verification.google = process.env.GOOGLE_SITE_VERIFICATION;
  if (process.env.YANDEX_VERIFICATION) verification.yandex = process.env.YANDEX_VERIFICATION;
  return {
    metadataBase: siteUrl(),
    title: `${SITE_NAME} — ${SITE_TAGLINE}`,
    description: SITE_DESCRIPTION,
    applicationName: SITE_NAME,
    openGraph: { type: "website", siteName: SITE_NAME, locale: "ru_RU", title: `${SITE_NAME} — ${SITE_TAGLINE}`, description: SITE_DESCRIPTION },
    twitter: { card: "summary_large_image", title: `${SITE_NAME} — ${SITE_TAGLINE}`, description: SITE_DESCRIPTION },
    verification,
    icons: {
      icon: [
        { url: "/brand/png/favicon-32.png", sizes: "32x32", type: "image/png" },
        { url: "/brand/png/favicon-192.png", sizes: "192x192", type: "image/png" },
      ],
      apple: [{ url: "/brand/png/favicon-192.png", sizes: "192x192", type: "image/png" }],
    },
  };
}

// Цвет браузерной панели — фон страницы в обеих темах (см. globals.css).
export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#F0F0FA" },
    { media: "(prefers-color-scheme: dark)", color: "#0B0B16" },
  ],
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html
      lang="ru"
      // next-themes выставляет class на <html> до гидратации по инлайн-
      // скрипту — атрибут на первом рендере сервера и клиента расходится
      // намеренно, это ожидаемо и подавляется здесь, а не баг.
      suppressHydrationWarning
      className={`h-full antialiased`}
    >
      {/* Шапка — не здесь: у публичных страниц (лендинг, вход) своя лёгкая
          шапка, у авторизованного приложения — каркас с сайдбаром
          (см. (app)/layout.tsx, (auth)/layout.tsx). Общего для всех головного
          компонента больше нет — их аудитории слишком разные. */}
      <body className="min-h-full flex flex-col font-sans">
        <ThemeProvider>
          {/* Один провайдер на всё приложение — Radix Tooltip.Root падает
              без него, а плодить обёртку у каждого <Tooltip> незачем.
              delayDuration — задержка подсказок по всему приложению. */}
          <TooltipProvider delayDuration={200}>
            <RouteProgress />
            <OfflineBanner />
            <KeepFormOnError />
            <InputModality />
            {children}
            <Toaster position="bottom-right" />
          </TooltipProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
