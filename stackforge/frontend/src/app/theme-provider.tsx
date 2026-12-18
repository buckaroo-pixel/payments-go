"use client";

import { ThemeProvider as NextThemesProvider } from "next-themes";

// Тема — light по умолчанию (осознанный выбор бренда, не системная), с
// ручным переключением на dark/системную (см. features/theme-toggle).
// attribute="class" переключает класс .dark на <html>, на который завязан
// кастомный dark-вариант в globals.css.
export function ThemeProvider({ children }: { children: React.ReactNode }) {
  return (
    <NextThemesProvider attribute="class" defaultTheme="light" enableSystem disableTransitionOnChange>
      {children}
    </NextThemesProvider>
  );
}
