import { cn } from "cn";

// Маскот Stacky — не собирается на фронте вручную: картинку рисует сервер
// (backend internal/avatar/stacky.go, те же маски 32×32 и палитры, что у
// настоящих кабуто-шлемов, см. shapes/stacky_dome.txt, stacky_crest.txt,
// stacky_visor.txt), фронт только показывает готовый SVG через прокси
// /api/assistant/avatar (эндпоинт публичный, без пользовательских данных —
// см. backend assistant/adapters/in/http/avatar.go).
export function StackyAvatar({ size = 28, className }: { size?: number; className?: string }) {
  return (
    <span
      className={cn("inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-brand-soft", className)}
      style={{ width: size, height: size }}
    >
      {/* eslint-disable-next-line @next/next/no-img-element -- SVG из core-api через прокси, оптимизатор картинок тут не нужен */}
      <img src="/api/assistant/avatar" alt="" aria-hidden width={size} height={size} className="size-full p-0.5" />
    </span>
  );
}
