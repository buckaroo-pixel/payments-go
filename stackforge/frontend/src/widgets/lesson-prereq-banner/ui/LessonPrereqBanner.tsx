import Link from "next/link";
import { Info } from "lucide-react";
import type { LessonListItem } from "@/entities/lesson";

// Мягкое предупреждение, не замок (см. CLAUDE.md, "Чего делать НЕ надо" —
// "Замки в оглавлении курса" отменены окончательно): открыть урок с
// непройденными предпосылками можно всегда, баннер только сообщает об этом.
// Предпосылка — только урок С ЗАДАЧАМИ до текущего по position; уроки-теория
// (has_tasks=false) в список никогда не попадают — их нечего "не пройти".
export function skippedPrereqs(lessons: LessonListItem[], current: LessonListItem): LessonListItem[] {
  return lessons.filter((l) => l.position < current.position && l.has_tasks && l.tasks_passed < l.tasks_total);
}

function pad2(n: number): string {
  return String(n).padStart(2, "0");
}

function joinRu(nodes: React.ReactNode[]): React.ReactNode {
  return nodes.map((node, i) => (
    <span key={i}>
      {i > 0 && (i === nodes.length - 1 ? " и " : ", ")}
      {node}
    </span>
  ));
}

export function LessonPrereqBanner({ courseId, skipped }: { courseId: string; skipped: LessonListItem[] }) {
  if (skipped.length === 0) return null;

  const links = skipped.map((l) => (
    <Link key={l.id} href={`/courses/${courseId}/lessons/${l.id}`} className="text-foreground underline hover:no-underline">
      {pad2(l.position)}
    </Link>
  ));

  return (
    <div className="mb-4 flex items-start gap-2.5 rounded-md border bg-muted px-4 py-3">
      <Info className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
      <p className="text-[13.5px] leading-relaxed text-muted-foreground">
        Ты пропустил {skipped.length === 1 ? "урок" : "уроки"} {joinRu(links)} — задачи там ещё не решены.
      </p>
    </div>
  );
}
