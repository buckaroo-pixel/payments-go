import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Button } from "./button";
import { Eyebrow } from "./kit";

// Экран 404: страницы нет или она недоступна этому пользователю (чужая
// дуэль, непроверенная задача и т. п. — сервер отвечает 404 одинаково,
// чтобы не выдавать, что именно существует). primary — ember у кнопки
// «На главную»: в каркасе приложения это единственный CTA экрана, на
// публичной странице ember уже в шапке сайта, поэтому там кнопка контурная.
export function NotFoundScreen({ primary = true, href = "/" }: { primary?: boolean; href?: string }) {
  return (
    <div className="mx-auto flex w-full max-w-lg flex-1 flex-col items-center justify-center gap-6 px-4 py-16 text-center">
      <Eyebrow tone="state">ошибка 404</Eyebrow>
      <div className="font-mono text-[88px] font-bold leading-none tracking-tight text-brand sm:text-[112px]">404</div>
      <div className="flex flex-col gap-2">
        <h1 className="font-mono text-[21px] font-bold tracking-tight">Такой страницы нет</h1>
        <p className="text-[14px] leading-relaxed text-muted-foreground">
          Адрес мог измениться, страницу удалили, или она недоступна вашему аккаунту. Проверьте ссылку или вернитесь на главную.
        </p>
      </div>
      <Button variant={primary ? "default" : "outline"} className="h-11 gap-2" asChild>
        <Link href={href}>
          На главную
          <ArrowRight className="size-4" />
        </Link>
      </Button>
    </div>
  );
}
