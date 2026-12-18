"use client";

import { useTransition } from "react";
import { Send } from "lucide-react";
import { toast } from "sonner";
import { sendDemoRequestToCRM } from "../api/send-to-crm";
import { Button } from "@/shared/ui/button";

export function SendToCRMButton({ id }: { id: number }) {
  const [pending, startTransition] = useTransition();
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="h-8 gap-1.5 font-mono text-[12px]"
      disabled={pending}
      onClick={() =>
        startTransition(async () => {
          const res = await sendDemoRequestToCRM(id);
          if (res.error) toast.error(res.error);
          else toast.success("Заявка в CRM");
        })
      }
    >
      <Send className="size-3.5" />
      {pending ? "Отправляем…" : "в CRM"}
    </Button>
  );
}
