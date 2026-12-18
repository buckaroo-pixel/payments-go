"use client";

import { useState } from "react";
import type { TaskReaction } from "@/entities/task";
import { ReactionButtons, type Reaction, type ReactionState } from "@/shared/ui/ReactionButtons";
import { rateTask } from "../api/rate-task";

/** «Нравится / не нравится» у задачи (подвал левой панели страницы задачи). */
export function TaskReactions({ taskId, initial }: { taskId: number; initial: TaskReaction }) {
  const [state, setState] = useState<ReactionState>({ likeCount: initial.like_count, mine: initial.my_reaction });
  async function send(value: Reaction): Promise<ReactionState> {
    const res = await rateTask(taskId, value);
    return { likeCount: res.like_count, mine: res.my_reaction };
  }
  return <ReactionButtons state={state} onChange={setState} send={send} size="sm" />;
}
