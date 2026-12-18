import Link from "next/link";
import { Check } from "lucide-react";
import type { SimilarTask } from "@/entities/task";
import { difficultyLabel, tierLabel } from "@/entities/task/model/types";

/** «Похожие» — список в порядке сервера (общие теги, затем близость тира). */
export function SimilarList({ tasks }: { tasks: SimilarTask[] }) {
  return (
    <ul className="flex flex-col divide-y rounded-md border">
      {tasks.map((t) => {
        const href = t.course_id != null ? `/courses/${t.course_id}/tasks/${t.id}` : `/missions/${t.id}`;
        const tier = tierLabel(t);
        return (
          <li key={t.id}>
            <Link href={href} className="flex min-w-0 items-center gap-2.5 px-3 py-2.5 hover:bg-accent">
              {t.state === "solved" ? (
                <Check className="size-3.5 shrink-0 text-success" aria-label="решена" />
              ) : (
                <span className={t.state === "attempted" ? "size-1.5 shrink-0 rounded-full bg-state" : "size-1.5 shrink-0"} aria-hidden="true" />
              )}
              <span className="min-w-0 flex-1 truncate text-[13px]">{t.title}</span>
              <span className="shrink-0 font-mono text-[11px] text-muted-foreground">
                {tier ?? difficultyLabel[t.difficulty]}
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
