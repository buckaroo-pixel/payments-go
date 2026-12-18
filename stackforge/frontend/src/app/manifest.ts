import type { MetadataRoute } from "next";
import { SITE_DESCRIPTION, SITE_NAME } from "@/shared/seo/site";

// Манифест веб-приложения: название, цвета и иконки — для установки на экран
// «Домой» и аккуратного вида в браузерах.
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: SITE_NAME,
    short_name: SITE_NAME,
    description: SITE_DESCRIPTION,
    lang: "ru",
    start_url: "/",
    display: "standalone",
    background_color: "#F0F0FA",
    theme_color: "#312e81",
    icons: [
      { src: "/brand/png/favicon-192.png", sizes: "192x192", type: "image/png" },
      { src: "/brand/png/favicon-32.png", sizes: "32x32", type: "image/png" },
    ],
  };
}
