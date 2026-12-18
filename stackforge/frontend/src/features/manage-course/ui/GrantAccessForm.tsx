"use client";

import { useActionState, useEffect } from "react";
import { toast } from "sonner";
import { grantCourseAccess } from "../api/manage-course";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";

// GrantAccessForm — администратор записывает человека на курс по нику или почте:
// платный платформенный курс — после оплаты вне платформы; вузовский — без
// приглашения. Повтор для того же человека — не ошибка.
export function GrantAccessForm({ courseId }: { courseId: number }) {
  const [state, formAction, pending] = useActionState(grantCourseAccess.bind(null, courseId), {});

  useEffect(() => {
    if (state.error) toast.error(state.error);
    else if (state.granted) toast.success(`Доступ выдан: ${state.granted}`);
  }, [state]);

  return (
    <form action={formAction} key={state.granted ?? "new"} className="flex max-w-md items-center gap-2">
      <Input name="login" placeholder="Ник или почта" aria-label="Ник или почта" required />
      <Button type="submit" variant="outline" disabled={pending} className="shrink-0">
        {pending ? "Выдаём…" : "Выдать доступ"}
      </Button>
    </form>
  );
}
