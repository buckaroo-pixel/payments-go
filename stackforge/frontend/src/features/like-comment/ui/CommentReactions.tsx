"use client";

import type { CommentReply } from "@/entities/comment";
import { ReactionButtons, type Reaction, type ReactionState } from "@/shared/ui/ReactionButtons";
import { reactToComment } from "../api/react-to-comment";

type Reactable = Pick<CommentReply, "id" | "like_count" | "liked_by_me" | "disliked_by_me">;

function toState(c: Reactable): ReactionState {
  return { likeCount: c.like_count, mine: c.liked_by_me ? "like" : c.disliked_by_me ? "dislike" : null };
}

/** «Нравится / не нравится» у комментария; onChange — поля комментария после реакции. */
export function CommentReactions({
  comment,
  onChange,
}: {
  comment: Reactable;
  onChange: (patch: Pick<CommentReply, "like_count" | "liked_by_me" | "disliked_by_me">) => void;
}) {
  function apply(s: ReactionState) {
    onChange({ like_count: s.likeCount, liked_by_me: s.mine === "like", disliked_by_me: s.mine === "dislike" });
  }
  async function send(value: Reaction): Promise<ReactionState> {
    return toState(await reactToComment(comment.id, value));
  }
  return <ReactionButtons state={toState(comment)} onChange={apply} send={send} />;
}
