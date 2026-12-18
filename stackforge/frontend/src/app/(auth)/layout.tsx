import type { Metadata } from "next";
import { SiteHeader } from "@/widgets/site-header";

// Вход, восстановление пароля, подтверждения и приглашения — служебные страницы
// (часть адресов несёт одноразовые токены): в выдачу не нужны.
export const metadata: Metadata = { robots: { index: false, follow: false } };

export default function AuthGroupLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="flex min-h-full flex-1 flex-col">
      <SiteHeader />
      <main className="flex flex-1 flex-col">{children}</main>
    </div>
  );
}
