import Link from "next/link";
import { ArrowRight, Building2 } from "lucide-react";
import { cn } from "cn";
import { Card, CardContent } from "@/shared/ui/card";
import { Progress } from "@/shared/ui/progress";
import { Eyebrow } from "@/shared/ui/kit";

interface GroupCardProps {
  group: { id: number; name: string; institution: string; term?: string };
  compact?: boolean;
  // Только для compact — сводка потока (см. обзор мастерской, widgets/ops).
  courseTitle?: string;
  averageProgress?: number;
  attentionCount?: number;
  className?: string;
}

/**
 * Карточка потока — одна и та же и в списке /groups (полная), и в компактной
 * форме в обзоре мастерской (см. CLAUDE.md, "Курсы и потоки на /admin") —
 * не вторая реализация с той же логикой, а вариант одного компонента.
 */
export function GroupCard({ group, compact, courseTitle, averageProgress, attentionCount, className }: GroupCardProps) {
  if (compact) {
    return (
      <Link href={`/groups/${group.id}`} className={cn("block", className)}>
        <div className="mb-1.5 flex items-baseline justify-between gap-2">
          <span className="flex min-w-0 items-center gap-1.5">
            <Building2 className="size-3.5 shrink-0 text-muted-foreground" />
            <span className="truncate font-mono text-[12.5px]">
              {group.institution} · {group.name}
            </span>
          </span>
          <span className="shrink-0 font-mono text-[12px] text-muted-foreground">{averageProgress ?? 0}%</span>
        </div>
        <Progress value={averageProgress ?? 0} className="h-1.5" />
        <div className="mt-1.5 flex items-baseline justify-between gap-2 font-mono text-[11.5px] text-muted-foreground">
          <span className="truncate">{courseTitle}</span>
          {!!attentionCount && <span className="shrink-0 text-state">отстают {attentionCount}</span>}
        </div>
      </Link>
    );
  }

  return (
    <Link href={`/groups/${group.id}`} className={cn("group block", className)}>
      <Card className="transition-colors group-hover:border-brand">
        <CardContent className="flex items-center gap-3 p-4">
          <div className="min-w-0 flex-1">
            <Eyebrow tone="brand">{group.institution}</Eyebrow>
            <div className="mt-1.5 truncate font-mono text-[15px] font-bold tracking-tight">{group.name}</div>
            {group.term && <p className="mt-1 font-mono text-[11.5px] text-muted-foreground">{group.term}</p>}
          </div>
          <ArrowRight className="size-4 shrink-0 text-muted-foreground transition-transform group-hover:translate-x-0.5" />
        </CardContent>
      </Card>
    </Link>
  );
}
