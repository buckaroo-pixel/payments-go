import type { Metadata } from "next";
import { AppShell } from "@/widgets/app-shell";

// Кабинет за входом: роботу его нечего индексировать (без сессии он и так
// получает редирект на вход), а случайно открытые адреса не должны попасть в выдачу.
export const metadata: Metadata = { robots: { index: false, follow: false } };

export default function AppGroupLayout({ children }: { children: React.ReactNode }) {
  return <AppShell>{children}</AppShell>;
}
