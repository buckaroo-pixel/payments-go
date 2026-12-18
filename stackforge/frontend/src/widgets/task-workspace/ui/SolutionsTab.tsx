"use client";

import { profileHref } from "@/entities/user/model/href";
import Link from "next/link";
import { Code2, Lock } from "lucide-react";
import type { CommentReply, CommentThread } from "@/entities/comment";
import { CommentReactions } from "@/features/like-comment";
import { EmptyState } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { CodePane } from "@/shared/ui/kit";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";
import { Markdown } from "@/shared/ui/Markdown";

/**
 * «Решения» — чужие зачтённые решения. Решение на платформе публикует сам
 * автор: корневой комментарий «Дискуссии» всегда подкреплён его зачтённым
 * сабмитом, и код этого сабмита — и есть опубликованное решение. Отдельного
 * «показать все сабмиты всех» нет: чужой код без согласия автора не
 * показываем. Код открыт только решившим задачу (can_see_solutions — решает
 * сервер), остальным — честная блокировка, а не пустой список. Решения — из
 * уже загруженных страниц «Дискуссии»; пока у неё есть следующая страница,
 * «Показать ещё» подгружает её и здесь.
 */
export function SolutionsTab({
  threads,
  hasMore,
  onLoadMore,
  loadingMore,
  canSeeSolutions,
  currentUserId,
  languageNames,
  canShare,
  onShare,
  onPatch,
}: {
  threads: CommentThread[];
  hasMore: boolean;
  onLoadMore: () => void;
  loadingMore: boolean;
  canSeeSolutions: boolean;
  currentUserId: number;
  languageNames: Record<number, string>;
  // canShare — у зрителя есть зачтённое решение, он может опубликовать своё.
  canShare: boolean;
  onShare: () => void;
  onPatch: (id: number, fields: Partial<CommentReply>) => void;
}) {
  if (!canSeeSolutions) {
    return (
      <div className="px-5 py-6">
        <EmptyState
          icon={Lock}
          title="Решения откроются, когда вы решите задачу"
          description="Так чужой код не станет подсказкой раньше времени. Сдайте решение — и здесь появятся решения других вместе с разбором авторов."
        />
      </div>
    );
  }

  const solutions = threads.filter((t) => !t.deleted && t.has_solution && t.code);
  const more = hasMore && (
    <div className="flex justify-center px-5 py-4">
      <Button type="button" variant="outline" size="sm" onClick={onLoadMore} disabled={loadingMore}>
        {loadingMore ? "Загружаем…" : "Показать ещё"}
      </Button>
    </div>
  );
  // В загруженных ветках решений нет, но обсуждение не кончилось — не
  // «никто не поделился», а честное «дальше».
  if (solutions.length === 0 && hasMore) {
    return (
      <div className="flex flex-col items-center gap-1 px-5 py-6">
        <p className="text-center text-[13px] text-muted-foreground">В первых ветках обсуждения решений нет — они могут быть дальше.</p>
        {more}
      </div>
    );
  }
  if (solutions.length === 0) {
    return (
      <div className="px-5 py-6">
        <EmptyState
          icon={Code2}
          title="Пока никто не поделился решением"
          description="Решение появляется здесь, когда решивший оставляет комментарий в «Дискуссии» — к нему прикладывается его код."
          action={
            canShare ? (
              <Button type="button" variant="outline" size="sm" onClick={onShare}>
                Поделиться своим
              </Button>
            ) : undefined
          }
        />
      </div>
    );
  }

  return (
    <ul className="flex flex-col divide-y">
      {solutions.map((t) => (
        <li key={t.id} className="flex min-w-0 flex-col gap-2 px-5 py-4">
          <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
            {t.author_nickname ? (
              <Link href={profileHref(t.author_nickname)} className="font-mono text-[12.5px] font-bold hover:text-brand hover:underline">
                @{t.author_nickname}
              </Link>
            ) : (
              <span className="font-mono text-[12.5px] font-bold">@{t.author_name}</span>
            )}
            {t.user_id === currentUserId && <span className="font-mono text-[11px] text-brand">вы</span>}
            {t.language_id != null && languageNames[t.language_id] && (
              <span className="font-mono text-[11px] text-muted-foreground">{languageNames[t.language_id]}</span>
            )}
            <span className="ml-auto font-mono text-[11px] text-muted-foreground">
              <LocalDateTime value={t.created_at} />
            </span>
          </div>
          <Markdown size="sm" className="line-clamp-4 min-w-0 break-words text-muted-foreground">
            {t.text}
          </Markdown>
          <CodePane className="max-h-96">{t.code}</CodePane>
          <CommentReactions comment={t} onChange={(f) => onPatch(t.id, f)} />
        </li>
      ))}
      {more && <li>{more}</li>}
    </ul>
  );
}
