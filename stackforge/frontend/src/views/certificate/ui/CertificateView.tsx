import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { requireSession } from "@/shared/session";
import { getCertificate } from "@/entities/review";
import { PageContainer } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { Eyebrow } from "@/shared/ui/kit";
import { plural } from "@/shared/lib";
import { PrintButton } from "./PrintButton";

const dateFormat = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" });

// Сертификат о прохождении платформенного курса. Всё содержимое считает сервер
// (GET /courses/{id}/certificate); нет сертификата — курс не пройден или это
// курс вуза, экрана тогда нет. Печать: класс .certificate оставляет на листе
// только сам сертификат (см. @media print в globals.css).
export async function CertificateView({ courseId }: { courseId: string }) {
  const session = await requireSession();
  const cert = await getCertificate(session.accessToken, courseId);
  if (!cert) notFound();

  return (
    <PageContainer className="max-w-4xl">
      <div className="mb-4 flex flex-wrap items-center gap-3 print:hidden">
        <Button variant="ghost" size="sm" asChild>
          <Link href={`/courses/${cert.course_id}`}>
            <ArrowLeft aria-hidden />К курсу
          </Link>
        </Button>
        <PrintButton />
      </div>

      <article className="certificate flex flex-col items-center gap-5 border-2 border-brand bg-card px-6 py-12 text-center sm:px-14 sm:py-16">
        <Eyebrow tone="brand">сертификат о прохождении курса</Eyebrow>
        <p className="text-sm text-muted-foreground">Настоящим подтверждается, что</p>
        <h1 className="break-words font-mono text-3xl font-bold leading-tight tracking-tight sm:text-4xl">{cert.student_name}</h1>
        <p className="text-sm text-muted-foreground">успешно прошёл(а) курс</p>
        <h2 className="max-w-2xl break-words font-mono text-2xl font-bold leading-snug tracking-tight text-brand">{cert.course_title}</h2>
        <p className="font-mono text-[13px] text-muted-foreground">
          {cert.lessons_count} {plural(cert.lessons_count, ["урок", "урока", "уроков"])} · {cert.tasks_count}{" "}
          {plural(cert.tasks_count, ["задача", "задачи", "задач"])} · {cert.days} {plural(cert.days, ["день", "дня", "дней"])}
        </p>
        <dl className="mt-6 grid w-full max-w-md grid-cols-2 gap-6 border-t pt-6 font-mono text-[13px]">
          <div>
            <dt className="mb-1 text-muted-foreground">дата завершения</dt>
            <dd>{dateFormat.format(new Date(cert.completed_at))}</dd>
          </div>
          <div>
            <dt className="mb-1 text-muted-foreground">номер</dt>
            <dd>{cert.number}</dd>
          </div>
        </dl>
        {cert.verify_url && (
          <p className="max-w-full break-all text-[12px] text-muted-foreground">
            Подлинность можно проверить: <span className="font-mono text-foreground">{cert.verify_url}</span>
          </p>
        )}
        <p className="font-mono text-[12px] tracking-[0.12em] text-muted-foreground">STACKFORGE</p>
      </article>
    </PageContainer>
  );
}
