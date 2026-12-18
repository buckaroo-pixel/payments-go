"use client";

import { useActionState, useEffect } from "react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";
import { requestRematch, type RespondState } from "@/features/respond-to-duel/api/respond-to-duel";
import { Button } from "@/shared/ui/button";

const initialState: RespondState = {};

// Реванш связан с исходной дуэлью на сервере. Поэтому предложение видят
// оба участника в старой комнате, а одновременный клик не создаёт две гонки.
export function RematchButton({ duelId }: { duelId: number }) {
  const router = useRouter();
  const action = requestRematch.bind(null, duelId);
  const [state, formAction, pending] = useActionState(action, initialState);

  useEffect(() => {
    if (state.duel) {
      toast.success("Реванш предложен");
      router.push(`/duels/${state.duel.id}`);
    }
    else if (state.error) toast.error(state.error);
  }, [router, state]);

  if (state.duel) {
    return (
      <Button className="h-11" disabled>
        Вызов отправлен
      </Button>
    );
  }

  return (
    <form action={formAction}>
      <Button type="submit" className="h-11" disabled={pending}>
        {pending ? "Создаём…" : "Предложить реванш"}
      </Button>
    </form>
  );
}
