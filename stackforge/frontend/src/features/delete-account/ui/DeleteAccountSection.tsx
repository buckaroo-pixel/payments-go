"use client";

import { useState, useTransition } from "react";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/shared/ui/dialog";
import { deleteAccount } from "../api/delete-account";

// Опасная зона: удаление аккаунта. Подтверждение — модалка с паролем; ошибки
// сервера (единственный админ, есть потоки) показываются в самой модалке, не
// закрывая её.
export function DeleteAccountSection() {
  const [open, setOpen] = useState(false);
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();

  function submit() {
    setError(null);
    startTransition(async () => {
      const res = await deleteAccount(password);
      // При успехе действие уводит на /login — сюда доходит только ошибка.
      if (res.error) setError(res.error);
    });
  }

  return (
    <div className="flex flex-col gap-3 rounded-md border border-destructive/40 p-4">
      <div className="flex flex-col gap-1">
        <h3 className="font-mono text-sm font-bold text-destructive">Удаление аккаунта</h3>
        <p className="text-sm text-muted-foreground">
          Аккаунт, решения, дуэли, комментарии, чаты Stacky и прогресс по курсам удаляются без возможности восстановления. Единственный администратор и владелец потоков удалить аккаунт не могут.
        </p>
      </div>
      <Dialog
        open={open}
        onOpenChange={(o) => {
          if (pending) return;
          setOpen(o);
          if (!o) {
            setPassword("");
            setError(null);
          }
        }}
      >
        <DialogTrigger asChild>
          <Button type="button" variant="destructive" size="sm" className="self-start">
            Удалить аккаунт
          </Button>
        </DialogTrigger>
        <DialogContent className="sm:max-w-sm" showCloseButton={false}>
          <DialogHeader>
            <DialogTitle className="font-mono text-[16px] font-bold">Удалить аккаунт?</DialogTitle>
            <DialogDescription>Это действие нельзя отменить. Для подтверждения введите пароль.</DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              submit();
            }}
            className="flex flex-col gap-3"
          >
            <div>
              <Label htmlFor="delete_password" className="mb-1">
                Пароль
              </Label>
              <Input
                id="delete_password"
                type="password"
                autoComplete="current-password"
                autoFocus
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </div>
            {error && <p className="text-sm text-destructive">{error}</p>}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Отмена
              </Button>
              <Button type="submit" variant="destructive" disabled={pending || !password}>
                {pending ? "Удаляем…" : "Удалить навсегда"}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </div>
  );
}
