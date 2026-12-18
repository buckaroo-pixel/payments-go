"use client";

import Link from "next/link";
import { useAuthSheet } from "../model/context";
import type { AuthTab } from "./AuthTabs";

// AuthLink — ссылка «Войти»/«Начать»/«Регистрация»: на странице с шторкой
// (AuthSheetProvider) открывает её, не покидая страницы; без шторки (или с
// Ctrl/Cmd/средней кнопкой — «открыть в новой вкладке») — обычный переход на href.
// Подходит под Button asChild: все свойства (className и т. д.) пробрасываются.
export function AuthLink({ mode, callbackUrl, onClick, ...props }: { mode: AuthTab; callbackUrl?: string } & React.ComponentProps<typeof Link>) {
  const sheet = useAuthSheet();
  return (
    <Link
      {...props}
      onClick={(e) => {
        onClick?.(e);
        if (e.defaultPrevented || !sheet) return;
        if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
        e.preventDefault();
        sheet.open(mode, callbackUrl);
      }}
    />
  );
}
