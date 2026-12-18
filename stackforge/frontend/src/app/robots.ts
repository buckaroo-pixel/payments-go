import type { MetadataRoute } from "next";
import { absoluteUrl } from "@/shared/seo/site";

// Строится на запросе: адрес сайта берётся из окружения контейнера.
export const dynamic = "force-dynamic";

// Индексируется лендинг и публичная витрина курсов. Всё остальное — кабинет за
// входом и служебные страницы (вход, сброс пароля, приглашения): роботу там
// нечего делать, а часть адресов несёт одноразовые токены.
export default function robots(): MetadataRoute.Robots {
  return {
    rules: [
      {
        userAgent: "*",
        allow: ["/", "/catalog"],
        disallow: [
          "/api/",
          "/admin",
          "/login",
          "/forgot-password",
          "/reset-password",
          "/verify-email",
          "/verify/",
          "/confirm-email-change",
          "/invite/",
          "/session-expired",
          "/courses",
          "/missions",
          "/duels",
          "/groups",
          "/leaderboard",
          "/stacky",
          "/profile",
          "/users",
          "/me",
        ],
      },
    ],
    sitemap: absoluteUrl("/sitemap.xml"),
    host: absoluteUrl("/"),
  };
}
