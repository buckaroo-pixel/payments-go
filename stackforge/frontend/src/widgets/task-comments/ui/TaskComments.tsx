"use client";

import Link from "next/link";
import { profileHref } from "@/entities/user/model/href";
import { useState, useTransition } from "react";
import { ChevronDown, CornerDownRight, Lock, MessageSquare, Reply } from "lucide-react";
import { toast } from "sonner";
import type { CommentList, CommentReply, CommentSort, CommentThread } from "@/entities/comment";
import { COMMENT_SORTS, addReplyComment, addRootComment, patchComment, removeComment } from "@/entities/comment/model/types";
import type { Submission } from "@/entities/submission";
import { leaveComment } from "@/features/leave-comment";
import { CommentReactions } from "@/features/like-comment";
import { DeleteCommentButton } from "@/features/delete-comment";
import { cn } from "cn";
import { EmptyState } from "@/shared/ui";
import { Markdown } from "@/shared/ui/Markdown";
import { CodePane, Eyebrow } from "@/shared/ui/kit";
import { Button } from "@/shared/ui/button";
import { MarkdownEditor } from "@/shared/ui/MarkdownEditor";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/shared/ui/dropdown-menu";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";
import { UserAvatar } from "@/entities/avatar/ui/UserAvatar";

type ReplyTarget = { threadId: number; commentId: number; nickname: string };

/**
 * «Дискуссия» задачи: правила, форма нового комментария и ветки (корень +
 * ответы в один уровень). Список — управляемый: загруженные страницы веток
 * держит страница задачи (из них же вкладка «Решения», а счётчик в подвале —
 * comment_count сервера), здесь только изменения поверх. Порядок веток —
 * серверный, реакции его не пересчитывают; «Показать ещё» дописывает
 * следующую страницу в том же порядке.
 *
 * Правила, которые держит сервер: комментировать и отвечать можно только
 * своим зачтённым решением (passedSubmissions); код решения автора виден
 * только решившим задачу (canSeeSolutions); удалённый корень с ответами
 * остаётся заглушкой «комментарий удалён».
 */
export function TaskComments({
  taskId,
  comments,
  onCommentsChange,
  onLoadMore,
  loadingMore = false,
  canSeeSolutions,
  passedSubmissions,
  currentUserId,
  canModerate,
  languageNames,
  sort,
  onSortChange,
  sorting = false,
}: {
  taskId: number;
  comments: CommentList;
  onCommentsChange: (next: CommentList) => void;
  // Следующая страница веток (есть, пока у comments есть next_cursor).
  onLoadMore: () => void;
  loadingMore?: boolean;
  canSeeSolutions: boolean;
  passedSubmissions: Submission[];
  // Удалять можно свои, а преподавателю/админу — любые (как проверяет core-api).
  currentUserId: number;
  canModerate: boolean;
  languageNames: Record<number, string>;
  // Порядок веток — серверный: смена перечитывает список (sorting — идёт запрос).
  sort: CommentSort;
  onSortChange: (sort: CommentSort) => void;
  sorting?: boolean;
}) {
  const [replyTo, setReplyTo] = useState<ReplyTarget | null>(null);
  const canWrite = passedSubmissions.length > 0;

  const { threads } = comments;

  function patch(id: number, fields: Partial<CommentReply>) {
    onCommentsChange(patchComment(comments, id, fields));
  }

  function remove(id: number) {
    onCommentsChange(removeComment(comments, id));
  }

  function addRoot(comment: CommentThread) {
    onCommentsChange(addRootComment(comments, comment));
  }

  function addReply(reply: CommentReply) {
    onCommentsChange(addReplyComment(comments, reply));
    setReplyTo(null);
  }

  return (
    <div className="flex flex-col gap-5">
      <DiscussionRules />

      {canWrite ? (
        <CommentForm taskId={taskId} passedSubmissions={passedSubmissions} onCreated={(c) => addRoot(c as CommentThread)} />
      ) : (
        <p className="text-[13px] text-muted-foreground">Писать в обсуждение можно после того, как задача будет зачтена.</p>
      )}

      {comments.total_count > 1 && (
        <div className="flex justify-end">
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm" disabled={sorting} className="h-8 gap-1.5 font-mono text-[12px]">
                {COMMENT_SORTS.find((s) => s.key === sort)?.label}
                <ChevronDown className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuRadioGroup value={sort} onValueChange={(v) => onSortChange(v as CommentSort)}>
                {COMMENT_SORTS.map((s) => (
                  <DropdownMenuRadioItem key={s.key} value={s.key}>
                    {s.label}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      )}

      {threads.length === 0 ? (
        <EmptyState icon={MessageSquare} title="Обсуждение пока пустое" description="Решившие задачу могут рассказать, как шли к ответу." />
      ) : (
        <ul className={cn("flex flex-col divide-y border-y", sorting && "opacity-60")}>
          {threads.map((t) => (
            <li key={t.id} className="py-4">
              <CommentItem
                comment={t}
                canDelete={!t.deleted && (t.user_id === currentUserId || canModerate)}
                canReply={canWrite && !t.deleted}
                onReply={() => setReplyTo({ threadId: t.id, commentId: t.id, nickname: t.author_nickname })}
                onPatch={(f) => patch(t.id, f)}
                onDeleted={() => remove(t.id)}
              />
              {!t.deleted && t.has_solution && (
                <SolutionSpoiler thread={t} canSee={canSeeSolutions} languageNames={languageNames} />
              )}
              {(t.replies.length > 0 || replyTo?.threadId === t.id) && (
                <div className="mt-3 flex flex-col gap-3 border-l pl-4">
                  {t.replies.map((r) => (
                    <CommentItem
                      key={r.id}
                      comment={r}
                      canDelete={r.user_id === currentUserId || canModerate}
                      canReply={canWrite}
                      onReply={() => setReplyTo({ threadId: t.id, commentId: r.id, nickname: r.author_nickname })}
                      onPatch={(f) => patch(r.id, f)}
                      onDeleted={() => remove(r.id)}
                    />
                  ))}
                  {replyTo?.threadId === t.id && (
                    <CommentForm
                      taskId={taskId}
                      passedSubmissions={passedSubmissions}
                      parentId={replyTo.commentId}
                      replyToNickname={replyTo.nickname}
                      onCreated={(c) => addReply(c as CommentReply)}
                      onCancel={() => setReplyTo(null)}
                    />
                  )}
                </div>
              )}
            </li>
          ))}
        </ul>
      )}

      {comments.next_cursor && (
        <div className="flex justify-center">
          <Button type="button" variant="outline" size="sm" onClick={onLoadMore} disabled={loadingMore || sorting}>
            {loadingMore ? "Загружаем…" : "Показать ещё"}
          </Button>
        </div>
      )}
    </div>
  );
}

// Правила — коротко и перед формой: их читают, когда собираются писать.
function DiscussionRules() {
  return (
    <div className="rounded-md border bg-card p-4">
      <Eyebrow tone="brand">правила обсуждения</Eyebrow>
      <ul className="mt-2 list-disc space-y-1 pl-5 text-[13px] leading-relaxed text-muted-foreground">
        <li>Критикуйте решение, а не человека.</li>
        <li>Не вставляйте готовый код в текст: ваше решение уже приложено к комментарию и открыто только решившим.</li>
        <li>Подсказку давайте наводящим вопросом, а не ответом целиком.</li>
        <li>Уточнение к чужому комментарию — ответом в его ветку.</li>
      </ul>
    </div>
  );
}

function CommentItem({
  comment,
  canDelete,
  canReply,
  onReply,
  onPatch,
  onDeleted,
}: {
  comment: CommentReply;
  canDelete: boolean;
  canReply: boolean;
  onReply: () => void;
  onPatch: (fields: Partial<CommentReply>) => void;
  onDeleted: () => void;
}) {
  if (comment.deleted) {
    return <p className="text-[13px] italic text-muted-foreground">Комментарий удалён</p>;
  }
  return (
    <div className="flex min-w-0 gap-3">
      <UserAvatar userId={comment.user_id} />
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
          {comment.author_nickname ? (
            <Link href={profileHref(comment.author_nickname)} className="font-mono text-[12.5px] font-bold hover:text-brand hover:underline">
              @{comment.author_nickname}
            </Link>
          ) : (
            <span className="font-mono text-[12.5px] font-bold">@{comment.author_name}</span>
          )}
          {comment.reply_to_nickname && (
            <span className="flex items-center gap-1 font-mono text-[11px] text-muted-foreground">
              <CornerDownRight className="size-3" />
              ответ{" "}
              <Link href={profileHref(comment.reply_to_nickname)} className="hover:text-brand hover:underline">
                @{comment.reply_to_nickname}
              </Link>
            </span>
          )}
          <span className="ml-auto font-mono text-[11px] text-muted-foreground">
            <LocalDateTime value={comment.created_at} />
          </span>
        </div>
        <Markdown size="sm" className="min-w-0 break-words">
          {comment.text}
        </Markdown>
        <div className="flex items-center gap-2">
          <CommentReactions comment={comment} onChange={onPatch} />
          {canReply && (
            <Button type="button" variant="ghost" size="xs" onClick={onReply} className="gap-1 text-muted-foreground">
              <Reply className="size-3.5" />
              ответить
            </Button>
          )}
          {canDelete && (
            <span className="ml-auto">
              <DeleteCommentButton commentId={comment.id} onDeleted={onDeleted} />
            </span>
          )}
        </div>
      </div>
    </div>
  );
}

// Код решения автора — под катом: даже решившему он не нужен раскрытым в
// каждой ветке. Не решившему — честная строка вместо кода.
function SolutionSpoiler({
  thread,
  canSee,
  languageNames,
}: {
  thread: CommentThread;
  canSee: boolean;
  languageNames: Record<number, string>;
}) {
  if (!canSee || !thread.code) {
    return (
      <p className="mt-2 flex items-center gap-1.5 font-mono text-[11.5px] text-muted-foreground">
        <Lock className="size-3" />
        решение автора откроется, когда вы решите задачу
      </p>
    );
  }
  const lang = thread.language_id != null ? languageNames[thread.language_id] : undefined;
  return (
    <details className="group mt-2">
      <summary className="cursor-pointer list-none font-mono text-[11.5px] text-brand hover:underline">
        <span className="group-open:hidden">показать решение автора</span>
        <span className="hidden group-open:inline">скрыть решение автора</span>
        {lang ? ` · ${lang}` : ""}
      </summary>
      <CodePane className="mt-2 max-h-80">{thread.code}</CodePane>
    </details>
  );
}

function CommentForm({
  taskId,
  passedSubmissions,
  parentId,
  replyToNickname,
  onCreated,
  onCancel,
}: {
  taskId: number;
  passedSubmissions: Submission[];
  parentId?: number;
  replyToNickname?: string;
  onCreated: (comment: CommentThread | CommentReply) => void;
  onCancel?: () => void;
}) {
  const [pending, startTransition] = useTransition();
  const [text, setText] = useState("");
  const isReply = parentId != null;

  function handleSubmit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const fd = new FormData(e.currentTarget);
    startTransition(async () => {
      const res = await leaveComment(taskId, {}, fd);
      if (res.error || !res.comment) {
        toast.error(res.error ?? "не удалось оставить комментарий");
        return;
      }
      setText("");
      onCreated(res.comment);
      toast.success(isReply ? "Ответ добавлен" : "Комментарий добавлен");
    });
  }

  // Ответ подкрепляется последним зачтённым решением автоматически — выбор
  // решения нужен только корневому комментарию (его код увидят решившие).
  return (
    <form onSubmit={handleSubmit} className={cn("flex flex-col gap-2.5", isReply && "pt-1")}>
      {parentId != null && <input type="hidden" name="parent_id" value={parentId} />}
      {!isReply && passedSubmissions.length > 1 ? (
        <Select name="submission_id" defaultValue={String(passedSubmissions[0].id)}>
          <SelectTrigger className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {passedSubmissions.map((s) => (
              <SelectItem key={s.id} value={String(s.id)}>
                Решение от <LocalDateTime value={s.created_at} />
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      ) : (
        <input type="hidden" name="submission_id" value={passedSubmissions[0].id} />
      )}
      <MarkdownEditor
        name="text"
        required
        minRows={isReply ? 3 : 5}
        maxLength={4000}
        value={text}
        onValueChange={setText}
        placeholder={isReply ? `Ответ @${replyToNickname}…` : "Как вы шли к решению?"}
      />
      <div className="flex items-center gap-2">
        <Button type="submit" variant="outline" size="sm" disabled={pending || !text.trim()}>
          {pending ? "Отправляем…" : isReply ? "Ответить" : "Оставить комментарий"}
        </Button>
        {onCancel && (
          <Button type="button" variant="ghost" size="sm" onClick={onCancel} disabled={pending}>
            Отмена
          </Button>
        )}
      </div>
    </form>
  );
}
