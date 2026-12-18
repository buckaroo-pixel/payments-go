import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // standalone-сборка нужна для лёгкого рантайм-образа в Docker (см. frontend/Dockerfile)
  output: "standalone",
  // Дефолтный индикатор Next.js садится bottom-left — ровно там же, где в
  // новом каркасе профиль пользователя внизу сайдбара (см. AppShell); он
  // не влияет на прод-сборку, но в деве перекрывает аватар/ник каждый раз.
  devIndicators: false,
  // Заголовки безопасности (OWASP REST Security / HTTP Headers). CSP здесь —
  // ядро, которое не может сломать страницы: запрет встраивания в чужие
  // страницы, плагинов (<object>), подмены <base> и отправки форм на чужие
  // адреса. Политика на скрипты (script-src с nonce) — отдельная задача: ей
  // нужен динамический рендер всех страниц, nonce из proxy.ts поверх обёртки
  // Auth.js и проверка Monaco/xterm в браузере.
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Content-Security-Policy", value: "frame-ancestors 'none'; object-src 'none'; base-uri 'self'; form-action 'self'" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=(), usb=()" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Strict-Transport-Security", value: "max-age=31536000; includeSubDomains" },
        ],
      },
    ];
  },
};

export default nextConfig;
