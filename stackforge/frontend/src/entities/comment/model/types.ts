// CommentReply — комментарий в выдаче обсуждения (корень ветки или ответ).
// Удалённый корень с живыми ответами приходит заглушкой: deleted=true, без
// автора и текста. Числа «не нравится» сервер не отдаёт — только своя
// реакция (disliked_by_me).
export interface CommentReply {
  id: number;
  task_id: number;
  user_id: number;
  // parent_id — корень ветки (у ответа; ответ на ответ сервер крепит к
  // тому же корню, reply_to_nickname — кому отвечали).
  parent_id?: number;
  author_name: string;
  author_nickname: string;
  reply_to_nickname?: string;
  text: string;
  deleted: boolean;
  like_count: number;
  liked_by_me: boolean;
  disliked_by_me: boolean;
  created_at: string;
}

// CommentThread — корень ветки с ответами (по времени) и решением автора:
// has_solution — к комментарию приложен код зачтённого решения; сам код
// (code/language_id/output) приходит, только если его можно видеть
// (CommentList.can_see_solutions).
export interface CommentThread extends CommentReply {
  submission_id: number;
  has_solution: boolean;
  code?: string;
  language_id?: number;
  output?: string;
  replies: CommentReply[];
}

// CommentSort — порядок веток, считает сервер (?sort=): «Лучшие» — по оценке
// («нравится» минус «не нравится»), «Популярные» — по реакциям и ответам,
// «Новые» — свежие сверху.
export type CommentSort = "best" | "popular" | "new";

export const COMMENT_SORTS: { key: CommentSort; label: string }[] = [
  { key: "best", label: "Лучшие" },
  { key: "popular", label: "Популярные" },
  { key: "new", label: "Новые" },
];

// CommentList — GET /tasks/{id}/comments?sort=&cursor=: страница веток в
// порядке сервера (по умолчанию «Лучшие», см. CommentSort), по 20 веток;
// ответы ветки приходят все сразу. can_see_solutions — зритель решил задачу
// (или преподаватель): код чужих решений ему виден. total_count — веток во
// всём обсуждении, comment_count — живых комментариев в нём («Дискуссия ·
// N» — верно и тогда, когда загружена только первая страница). next_cursor
// нет — страница последняя.
export interface CommentList {
  can_see_solutions: boolean;
  threads: CommentThread[];
  limit: number;
  next_cursor?: string;
  total_count: number;
  comment_count: number;
}

export type CommentReactionValue = "like" | "dislike";

// CommentReactionState — ответ PUT /comments/{id}/reaction.
export interface CommentReactionState {
  id: number;
  like_count: number;
  liked_by_me: boolean;
  disliked_by_me: boolean;
}

// Правки загруженного обсуждения поверх ответа сервера: ветки меняются на
// месте, счётчики по всему обсуждению (total_count, comment_count) — на то
// же, на что их изменил сервер, без перечитывания.

/** Следующая страница: ветки дописываются в конец, уже показанные (порядок
 * «Лучших» живой — ветка могла сдвинуться между страницами) отбрасываются. */
export function appendCommentPage(list: CommentList, page: CommentList): CommentList {
  const seen = new Set(list.threads.map((t) => t.id));
  return { ...page, threads: [...list.threads, ...page.threads.filter((t) => !seen.has(t.id))] };
}

/** Новый корневой комментарий — сверху: свой свежий комментарий видно сразу,
 * даже если ветки дальше ещё не загружены. */
export function addRootComment(list: CommentList, thread: CommentThread): CommentList {
  if (list.threads.some((t) => t.id === thread.id)) return list;
  return {
    ...list,
    threads: [{ ...thread, replies: thread.replies ?? [] }, ...list.threads],
    total_count: list.total_count + 1,
    comment_count: list.comment_count + 1,
  };
}

export function addReplyComment(list: CommentList, reply: CommentReply): CommentList {
  const thread = list.threads.find((t) => t.id === reply.parent_id);
  if (!thread || thread.replies.some((r) => r.id === reply.id)) return list;
  return {
    ...list,
    threads: list.threads.map((t) => (t === thread ? { ...t, replies: [...t.replies, reply] } : t)),
    comment_count: list.comment_count + 1,
  };
}

/** Удаление повторяет правило сервера: корень с ответами — заглушка, без
 * ответов — ветка исчезает; ответ — исчезает. */
export function removeComment(list: CommentList, id: number): CommentList {
  let removed = false;
  let threadGone = false;
  const threads: CommentThread[] = [];
  for (const t of list.threads) {
    if (t.id === id) {
      if (t.deleted) {
        threads.push(t);
        continue;
      }
      removed = true;
      if (t.replies.length > 0) {
        threads.push({ ...t, deleted: true, text: "", author_name: "", author_nickname: "", has_solution: false, code: undefined, output: undefined });
      } else {
        threadGone = true;
      }
      continue;
    }
    const replies = t.replies.filter((r) => r.id !== id);
    if (replies.length === t.replies.length) {
      threads.push(t);
      continue;
    }
    removed = true;
    // Заглушка, у которой не осталось ответов, исчезает, как на сервере.
    if (t.deleted && replies.length === 0) {
      threadGone = true;
      continue;
    }
    threads.push({ ...t, replies });
  }
  if (!removed) return list;
  return {
    ...list,
    threads,
    total_count: list.total_count - (threadGone ? 1 : 0),
    comment_count: list.comment_count - 1,
  };
}

export function patchComment(list: CommentList, id: number, fields: Partial<CommentReply>): CommentList {
  return {
    ...list,
    threads: list.threads.map((t) =>
      t.id === id ? { ...t, ...fields } : { ...t, replies: t.replies.map((r) => (r.id === id ? { ...r, ...fields } : r)) },
    ),
  };
}
