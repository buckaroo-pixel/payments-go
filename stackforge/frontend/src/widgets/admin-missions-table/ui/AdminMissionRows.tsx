"use client";

import { useState, useTransition } from "react";
import Link from "next/link";
import { toast } from "sonner";
import type { MissionsPage, Task } from "@/entities/task";
// Прямые импорты: баррель @/entities/task тянет server-only API.
import { branchLabel } from "@/entities/task/model/types";
import { TaskTierBadge } from "@/entities/task/ui/TaskTierBadge";
import { TaskVerificationBadge } from "@/entities/task/ui/TaskVerificationBadge";
import { loadMoreCatalog } from "@/features/browse-missions";
import { Button } from "@/shared/ui/button";
import { TableBody, TableCell, TableRow } from "@/shared/ui/table";

// AdminMissionRows — строки каталога мастерской в порядке сервера (по дате
// создания) и «Показать ещё»: следующая страница дописывается в конец, как
// в «Миссиях». Повтор (задачу завели между запросами) отбрасываем по id.
export function AdminMissionRows({ page }: { page: MissionsPage }) {
  const [items, setItems] = useState<Task[]>(page.items);
  const [cursor, setCursor] = useState<string | undefined>(page.next_cursor);
  const [loading, startLoading] = useTransition();

  function loadMore() {
    if (!cursor) return;
    startLoading(async () => {
      try {
        const next = await loadMoreCatalog(cursor);
        setItems((prev) => {
          const seen = new Set(prev.map((t) => t.id));
          return [...prev, ...next.items.filter((t) => !seen.has(t.id))];
        });
        setCursor(next.next_cursor);
      } catch {
        toast.error("Не удалось загрузить ещё задачи — попробуйте ещё раз");
      }
    });
  }

  return (
    <>
      <TableBody>
        {items.map((t) => {
          const href = `/admin/tasks/${t.id}`;
          return (
            <TableRow key={t.id} className="cursor-pointer">
              <TableCell className="pl-4">
                <Link href={href} className="block">
                  <TaskTierBadge task={t} />
                </Link>
              </TableCell>
              <TableCell>
                <Link href={href} className="block">
                  <div className="text-[14px]">{t.title}</div>
                  {t.tags && t.tags.length > 0 && (
                    <div className="mt-1 flex flex-wrap gap-2 font-mono text-[11.5px] text-muted-foreground">
                      {t.tags.map((g) => (
                        <span key={g}>#{g}</span>
                      ))}
                    </div>
                  )}
                  <div className="mt-1 font-mono text-[11.5px] text-muted-foreground lg:hidden">
                    {branchLabel[t.type]}
                  </div>
                </Link>
              </TableCell>
              <TableCell className="hidden font-mono text-[11.5px] text-muted-foreground lg:table-cell">
                <Link href={href} className="block">
                  {branchLabel[t.type]}
                </Link>
              </TableCell>
              <TableCell>
                <Link href={href} className="block">
                  <TaskVerificationBadge task={t} />
                </Link>
              </TableCell>
              <TableCell className="hidden whitespace-nowrap text-right font-mono text-[12px] text-muted-foreground md:table-cell">
                <Link href={href} className="block">
                  {t.solved_count ?? 0}
                </Link>
              </TableCell>
              <TableCell className="whitespace-nowrap pr-4 text-right font-mono text-[12px]">
                <Link href={href} className="block">
                  {t.success_rate_pct !== undefined ? `${t.success_rate_pct}%` : <span className="text-muted-foreground">нет сдач</span>}
                </Link>
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
      {cursor && (
        <TableBody>
          <TableRow className="hover:bg-transparent">
            <TableCell colSpan={6} className="px-4 py-2 text-right">
              <Button type="button" variant="outline" size="sm" onClick={loadMore} disabled={loading}>
                {loading ? "Загружаем…" : `Показать ещё · ${items.length} из ${page.total_count}`}
              </Button>
            </TableCell>
          </TableRow>
        </TableBody>
      )}
    </>
  );
}
