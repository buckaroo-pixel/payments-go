import Link from "next/link";
import { AuthLink } from "@/widgets/auth-sheet";

const LINK_COLUMNS = [
  {
    title: "Платформа",
    links: [
      { label: "Каталог курсов", href: "/catalog" },
      { label: "Как это устроено", href: "#how" },
      { label: "Вузам", href: "#teachers" },
      { label: "Возможности", href: "#platform" },
      { label: "Вопросы", href: "#faq" },
    ],
  },
  {
    title: "Аккаунт",
    links: [
      { label: "Войти", href: "/login", auth: "sign-in" },
      { label: "Регистрация", href: "/login?tab=sign-up", auth: "sign-up" },
    ],
  },
] as const;

export function LandingFooter() {
  return (
    <footer className="border-t border-border bg-surface">
      <div className="mx-auto grid max-w-content gap-10 px-4 py-14 sm:px-6 md:grid-cols-[1.2fr_1fr_1fr]">
        <div className="flex flex-col gap-3">
          <Link href="/" className="flex items-center gap-2">
            {/* eslint-disable-next-line @next/next/no-img-element -- статичный брендовый SVG */}
            <img src="/brand/symbol.svg" alt="" className="h-6 w-6" />
            <span className="font-mono text-sm font-bold tracking-tight text-foreground">StackForge</span>
          </Link>
          <p className="max-w-xs text-sm text-muted-foreground">
            LMS-платформа для учебных заведений: курсы по вашим материалам с автопроверкой практики и
            прозрачным прогрессом группы.
          </p>
        </div>

        {LINK_COLUMNS.map((column) => (
          <div key={column.title} className="flex flex-col gap-3">
            <h3 className="font-mono text-xs font-medium tracking-wide text-muted-foreground uppercase">{column.title}</h3>
            <ul className="flex flex-col gap-2">
              {column.links.map((link) => (
                <li key={link.label}>
                  {"auth" in link ? (
                    <AuthLink mode={link.auth} href={link.href} className="text-sm text-muted-foreground hover:text-foreground">
                      {link.label}
                    </AuthLink>
                  ) : (
                    <Link href={link.href} className="text-sm text-muted-foreground hover:text-foreground">
                      {link.label}
                    </Link>
                  )}
                </li>
              ))}
            </ul>
          </div>
        ))}
      </div>

      <div className="border-t border-border">
        <div className="mx-auto max-w-content px-4 py-6 font-mono text-xs text-muted-foreground sm:px-6">© {new Date().getFullYear()} StackForge</div>
      </div>
    </footer>
  );
}
