// Next.js 16 переименовал middleware.ts в proxy.ts (см. node_modules/next/
// dist/docs/01-app/03-api-reference/file-conventions/proxy.md) — сама
// функция обязана называться `proxy`. Гейт роутов — callbacks.authorized в
// src/auth.ts; финальная проверка токена — на core-api (см.
// internal/auth.Service.Middleware). Вторая, не менее важная работа proxy —
// обновление сессии: протухший access_token обменивается здесь, и только
// здесь новая пара попадает в cookie (Server Component cookie писать не
// может — его обмен гасил бы refresh-токен, а в браузере оставался бы
// старый, и через 30 секунд сессия вылетала бы на вход).
export { auth as proxy } from "@/auth";

export const config = {
  // /login и /api/auth/* — иначе редирект на логин зациклится сам на себя.
  // /api/health — health-check оркестрации, должен быть доступен без сессии.
  // forgot-password/reset-password/verify-email — ссылки из писем и
  // восстановление доступа: их открывают как раз без сессии (раньше первые
  // две тоже уводили на /login — восстановить пароль разлогиненным было
  // нельзя). session-expired — закрывает протухшую сессию, которую proxy
  // уже не считает входом.
  // /api/payments/webhook — уведомления платёжного провайдера (без сессии, доверие
  // по подписи).
  // opengraph-image и manifest.webmanifest — SEO-ресурсы (картинка для соцсетей,
  // манифест): их читают роботы и браузеры без сессии, редирект на вход ломал бы
  // и карточку ссылки, и установку на экран.
  // "/" под proxy есть: это и лендинг, и Главная студента — именно на ней
  // чаще всего протухает access_token после перерыва. Пускать туда без
  // сессии решает callbacks.authorized (src/auth.ts). Статику из public/
  // (brand/*, favicon.ico и т.д.) нужно явно исключать по расширению —
  // иначе неавторизованный запрос к любой картинке редиректится на /login,
  // и <img> ломается. См. предупреждение в официальных доках про этот же
  // случай (node_modules/next/dist/docs/01-app/03-api-reference/
  // 03-file-conventions/proxy.md, "Matcher").
  matcher: [
    "/((?!api/auth|api/health|api/payments/webhook|login|session-expired|forgot-password|reset-password|verify-email|confirm-email-change|_next/static|_next/image|favicon\\.ico|opengraph-image|.*\\.(?:svg|png|jpg|jpeg|gif|webp|ico|css|js|map|txt|json|xml|webmanifest|woff2?)$).*)",
  ],
};
