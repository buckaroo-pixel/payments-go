"use client";

import { usePathname } from "next/navigation";
import { cn } from "cn";
import { isFullBleed } from "@/shared/lib/full-bleed";

// Разделы одного потока выглядят как вкладки и живут в общем nested layout.
// Для них ключ должен быть общим: иначе key={pathname} перемонтирует layout
// вместе с навигацией и локальный переход снова выглядит сменой страницы.
function transitionKey(pathname: string): string {
  // Stacky: переключение чатов не сбрасывает экран (рейка чатов живёт в
  // layout), поэтому анимации и перемонтирования между чатами нет.
  if (/^\/stacky(\/|$)/.test(pathname)) return "/stacky";
  const groupTab = pathname.match(/^\/groups\/([^/]+)(?:\/(?:journal|analytics))?\/?$/);
  return groupTab ? `/groups/${groupTab[1]}` : pathname;
}

/**
 * Обёртка рабочей области: решает full-bleed/паддинг+сетку по текущему пути
 * (нужен usePathname — client) и даёт единственный "крупный" переход каркаса
 * (смена экрана, 150 мс, fade + 4px вверх, см. CLAUDE.md, "Дизайн-система" →
 * "Анимации"). Ключ внутреннего div меняется между экранами, но остаётся
 * общим для вкладок одного потока — иначе локальная навигация перемонтировала
 * бы весь layout. <main> в (app)/layout.tsx между переходами не размонтируется.
 */
export function PageTransition({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const bleed = isFullBleed(pathname);

  return (
    <main
      id="main-content"
      tabIndex={-1}
      className={cn(
        "outline-none flex min-h-0 flex-1 flex-col overflow-y-auto",
        bleed ? "overflow-hidden" : "blueprint p-4 md:p-6",
      )}
    >
      <div
        key={transitionKey(pathname)}
        // Нижний отступ страницы — в конце PageContainer (см. shared/ui/PageContainer),
        // не здесь: эта обёртка ограничена высотой окна.
        className="flex min-h-0 flex-1 flex-col duration-150 animate-in fade-in slide-in-from-bottom-1"
      >
        {children}
      </div>
    </main>
  );
}
