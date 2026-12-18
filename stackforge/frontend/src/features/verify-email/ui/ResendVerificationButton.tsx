"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { requestEmailVerification } from "../api/verify-email";
import { Button } from "@/shared/ui/button";

// Тихое действие рядом с пометкой «почта не подтверждена» — ссылка, не CTA.
export function ResendVerificationButton() {
  const [pending, startTransition] = useTransition();

  function onClick() {
    startTransition(async () => {
      const res = await requestEmailVerification();
      if (res.error) {
        toast.error(res.error);
      } else if (res.alreadyVerified) {
        toast.success("Почта уже подтверждена");
      } else {
        toast.success("Письмо отправлено", { description: "Ссылка в нём действует 24 часа." });
      }
    });
  }

  return (
    <Button type="button" variant="link" size="sm" className="h-auto p-0" disabled={pending} onClick={onClick}>
      {pending ? "Отправляем…" : "Отправить письмо ещё раз"}
    </Button>
  );
}
