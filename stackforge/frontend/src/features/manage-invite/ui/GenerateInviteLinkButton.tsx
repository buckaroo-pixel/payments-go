"use client";

import { useActionState, useEffect } from "react";
import { Copy } from "lucide-react";
import { toast } from "sonner";
import { createInviteLink, type InviteFormState } from "../api/manage-invite";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";

const initialState: InviteFormState = {};

// Многоразовая ссылка на курс: срок и необязательный лимит записей. Одну
// ссылку можно отдать всей группе; список приглашений показывает, сколько
// человек по ней записалось, и позволяет её отозвать.
export function GenerateInviteLinkButton({ courseId }: { courseId: number }) {
  const action = createInviteLink.bind(null, courseId);
  const [state, formAction, pending] = useActionState(action, initialState);

  useEffect(() => {
    if (state.error) toast.error(state.error);
  }, [state]);

  // state.link появляется только после успешного клиентского сабмита формы,
  // поэтому к моменту рендера этой ветки мы уже точно на клиенте —
  // обращение к window здесь не создаёт рассинхрона с серверным рендером.
  async function handleCopy() {
    if (!state.link) return;
    try {
      await navigator.clipboard.writeText(`${window.location.origin}${state.link}`);
      toast.success("Ссылка скопирована");
    } catch {
      toast.error("не удалось скопировать ссылку");
    }
  }

  return (
    <div className="flex flex-col gap-2">
      <form action={formAction} className="flex flex-wrap items-end gap-2">
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="invite-ttl">Срок, дней</Label>
          <Input id="invite-ttl" name="ttl_days" type="number" min={1} max={30} defaultValue={7} className="h-9 w-24" />
        </div>
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="invite-max">Лимит записей</Label>
          <Input id="invite-max" name="max_uses" type="number" min={1} max={10000} placeholder="без лимита" className="h-9 w-36" />
        </div>
        <Button type="submit" variant="outline" disabled={pending} className="h-9">
          {pending ? "Создаём…" : "Создать ссылку"}
        </Button>
      </form>
      {state.link && (
        <div className="flex items-center gap-2">
          <Input readOnly value={`${window.location.origin}${state.link}`} className="font-mono text-xs" />
          <Button type="button" variant="outline" size="icon" onClick={handleCopy} aria-label="Скопировать ссылку">
            <Copy />
          </Button>
        </div>
      )}
    </div>
  );
}
