"use client";

import { useTransition } from "react";
import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { setBugReportState } from "../api/set-state";

export function BugReportStateButton({ id, state }: { id: number; state: "new" | "closed" }) {
  const [pending, startTransition] = useTransition();
  const next = state === "new" ? "closed" : "new";
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      disabled={pending}
      onClick={() =>
        startTransition(async () => {
          const res = await setBugReportState(id, next);
          if (res.error) toast.error(res.error);
        })
      }
    >
      {state === "new" ? "Закрыть" : "Вернуть в новые"}
    </Button>
  );
}
