import Link from "next/link";
import { BadgeCheck, SearchX } from "lucide-react";
import { getPublicCertificate } from "@/entities/review";
import { Button } from "@/shared/ui/button";
import { Eyebrow } from "@/shared/ui/kit";

const dateFormat = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

// Проверка подлинности сертификата по номеру (публичная, без входа). Нашёлся — показываем,
// на кого и за какой курс он выдан, чтобы сверить с бумагой. Нет — одно сообщение на все
// причины: опечатка, подделка и чужой код отличить нельзя намеренно.
export async function VerifyCertificateView({ number }: { number: string }) {
  const cert = await getPublicCertificate(number);
  return (
    <div className="mx-auto flex w-full max-w-xl flex-1 flex-col justify-center gap-6 px-4 py-12 sm:px-6">
      {cert ? (
        <section className="flex flex-col items-center gap-4 border-2 border-success/50 bg-card px-6 py-10 text-center">
          <BadgeCheck className="size-10 text-success" strokeWidth={1.5} aria-hidden />
          <Eyebrow>сертификат подлинный</Eyebrow>
          <h1 className="break-words font-mono text-2xl font-bold leading-tight tracking-tight">{cert.student_name}</h1>
          <p className="text-sm text-muted-foreground">успешно прошёл(а) курс</p>
          <h2 className="break-words font-mono text-xl font-bold leading-snug tracking-tight text-brand">{cert.course_title}</h2>
          <dl className="mt-2 grid w-full grid-cols-2 gap-6 border-t pt-5 font-mono text-[13px]">
            <div>
              <dt className="mb-1 text-muted-foreground">дата завершения</dt>
              <dd>{dateFormat.format(new Date(cert.completed_at))}</dd>
            </div>
            <div>
              <dt className="mb-1 text-muted-foreground">номер</dt>
              <dd className="break-all">{cert.number}</dd>
            </div>
          </dl>
          <p className="text-xs text-muted-foreground">Сверьте имя и курс с предъявленным сертификатом.</p>
        </section>
      ) : (
        <section className="flex flex-col items-center gap-4 border-2 border-state/50 bg-card px-6 py-10 text-center">
          <SearchX className="size-10 text-state" strokeWidth={1.5} aria-hidden />
          <h1 className="font-mono text-xl font-bold tracking-tight">Сертификат не найден</h1>
          <p className="text-sm text-muted-foreground">
            Сертификата с таким номером нет. Проверьте, что номер переписан целиком вместе с кодом после второго дефиса (например, SF-000123-K7M2QXP9) — или
            ссылка скопирована полностью.
          </p>
        </section>
      )}
      <Button variant="ghost" size="sm" className="self-center" asChild>
        <Link href="/catalog">Каталог курсов StackForge</Link>
      </Button>
    </div>
  );
}
