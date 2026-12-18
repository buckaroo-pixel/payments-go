import Link from "next/link";
import { ThemeToggle } from "@/features/theme-toggle";
import { ArrowRight } from "lucide-react";
import { Button } from "@/shared/ui/button";
import { AuthLink } from "@/widgets/auth-sheet";

// Якоря секций лендинга — с "/", чтобы и со страниц входа/восстановления
// ссылки вели на лендинг, а не в пустой якорь текущей страницы.
const NAV = [
  { href: "/catalog", label: "Курсы" },
  { href: "/#how", label: "Как это устроено" },
  { href: "/#teachers", label: "Вузам" },
  { href: "/#platform", label: "Возможности" },
  { href: "/#faq", label: "Вопросы" },
];

// Шапка публичной части сайта — одна и та же на лендинге и на входе,
// регистрации, восстановлении пароля, приглашении, чтобы переход между
// ними не менял каркас. У авторизованного приложения своя (AppShell).
export function SiteHeader() {
  return (
    <header className="sticky top-0 z-40 border-b border-border bg-surface/85 backdrop-blur-sm">
      <div className="mx-auto flex h-16 max-w-content items-center gap-6 px-4 sm:px-6">
        <Link href="/" className="flex shrink-0 items-center">
          {/* eslint-disable-next-line @next/next/no-img-element -- статичный брендовый SVG */}
          <img src="/brand/logo-horizontal.svg" alt="StackForge" className="block h-7 w-auto dark:hidden" />
          {/* eslint-disable-next-line @next/next/no-img-element -- статичный брендовый SVG */}
          <img src="/brand/logo-inverted.svg" alt="StackForge" className="hidden h-7 w-auto dark:block" />
        </Link>
        <nav className="hidden flex-1 items-center gap-6 lg:flex">
          {NAV.map((n) => (
            <a key={n.href} href={n.href} className="text-[13.5px] text-muted-foreground transition-colors hover:text-foreground">
              {n.label}
            </a>
          ))}
        </nav>
        <div className="ml-auto flex shrink-0 items-center gap-2">
          <ThemeToggle />
          <Button variant="ghost" asChild className="hidden sm:inline-flex">
            <AuthLink mode="sign-in" href="/login">
              Войти
            </AuthLink>
          </Button>
          <Button asChild className="gap-1.5">
            <AuthLink mode="sign-up" href="/login?tab=sign-up">
              Начать
              <ArrowRight />
            </AuthLink>
          </Button>
        </div>
      </div>
    </header>
  );
}
