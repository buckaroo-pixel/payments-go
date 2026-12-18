"use client";

import { useState, useTransition } from "react";
import { Copy, KeyRound, MailCheck, ShieldAlert, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { blockUser, issueResetLink, unblockUser, verifyUserEmail } from "../api/manage-user";

// Действия над аккаунтом в карточке пользователя: блокировка (с причиной),
// ссылка сброса пароля, ручное подтверждение почты. Блокировку админа и свою
// запрещает core-api — кнопки для них скрывает карточка.
export function UserAccountActions({
  userId,
  nickname,
  blocked,
  emailVerified,
  canBlock,
}: {
  userId: number;
  nickname: string;
  blocked: boolean;
  emailVerified: boolean;
  canBlock: boolean;
}) {
  const [pending, startTransition] = useTransition();
  const [blockOpen, setBlockOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [link, setLink] = useState<string | null>(null);

  function run(action: () => Promise<{ error?: string }>, ok: string, after?: () => void) {
    startTransition(async () => {
      const res = await action();
      if (res.error) toast.error(res.error);
      else {
        toast.success(ok);
        after?.();
      }
    });
  }

  function makeLink(sendEmail: boolean) {
    startTransition(async () => {
      const res = await issueResetLink(userId, sendEmail);
      if (res.error || !res.url) {
        toast.error(res.error ?? "Не удалось выписать ссылку");
        return;
      }
      setLink(res.url);
      if (sendEmail) toast[res.emailed ? "success" : "info"](res.emailed ? "Письмо отправлено" : "SMTP не настроен — передайте ссылку вручную");
    });
  }

  async function copy() {
    if (!link) return;
    try {
      await navigator.clipboard.writeText(link);
      toast.success("Ссылка скопирована");
    } catch {
      toast.error("Не удалось скопировать ссылку");
    }
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap gap-2">
        {blocked ? (
          <Button variant="outline" size="sm" disabled={pending} className="gap-1.5" onClick={() => run(() => unblockUser(userId), "Аккаунт разблокирован")}>
            <ShieldCheck className="size-3.5" />
            Разблокировать
          </Button>
        ) : (
          canBlock && (
            <Button variant="outline" size="sm" disabled={pending} className="gap-1.5 text-destructive hover:text-destructive" onClick={() => setBlockOpen(true)}>
              <ShieldAlert className="size-3.5" />
              Заблокировать
            </Button>
          )
        )}
        <Button variant="outline" size="sm" disabled={pending} className="gap-1.5" onClick={() => makeLink(false)}>
          <KeyRound className="size-3.5" />
          Ссылка для сброса пароля
        </Button>
        {!emailVerified && (
          <Button variant="outline" size="sm" disabled={pending} className="gap-1.5" onClick={() => run(() => verifyUserEmail(userId), "Почта подтверждена")}>
            <MailCheck className="size-3.5" />
            Подтвердить почту
          </Button>
        )}
      </div>

      {link && (
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="reset-link">Одноразовая ссылка, действует 24 часа</Label>
          <div className="flex items-center gap-2">
            <Input id="reset-link" readOnly value={link} className="font-mono text-xs" />
            <Button type="button" variant="outline" size="icon" onClick={copy} aria-label="Скопировать ссылку">
              <Copy />
            </Button>
            <Button type="button" variant="outline" size="sm" disabled={pending} onClick={() => makeLink(true)}>
              Отправить на почту
            </Button>
          </div>
        </div>
      )}

      <Dialog open={blockOpen} onOpenChange={(o) => !pending && setBlockOpen(o)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="font-mono text-[16px] font-bold">Заблокировать @{nickname}?</DialogTitle>
            <DialogDescription>
              Вход и продление сессии будут закрыты, активные сессии завершатся. Уже выданный доступ
              продержится не дольше 15 минут. Разблокировать можно в любой момент.
            </DialogDescription>
          </DialogHeader>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor="block-reason">Причина (увидит пользователь при входе)</Label>
            <Input id="block-reason" value={reason} maxLength={200} onChange={(e) => setReason(e.target.value)} placeholder="Например, нарушение правил" />
          </div>
          <DialogFooter>
            <Button variant="outline" disabled={pending} onClick={() => setBlockOpen(false)}>
              Отмена
            </Button>
            <Button
              variant="destructive"
              disabled={pending}
              onClick={() =>
                run(() => blockUser(userId, reason), "Аккаунт заблокирован", () => {
                  setBlockOpen(false);
                  setReason("");
                })
              }
            >
              {pending ? "Блокируем…" : "Заблокировать"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
