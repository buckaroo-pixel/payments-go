"use client";

import { useRef, useTransition } from "react";
import { LogOut } from "lucide-react";
import { signOutAction } from "../api/sign-out";
import { DropdownMenuItem } from "@/shared/ui/dropdown-menu";

// Пункт «Выход» для выпадающего меню: Radix-пункт не submit-кнопка, поэтому
// выход вызывается из onSelect. Меню не закрываем, пока выход идёт, и
// повторный выбор игнорируем — второй вызов гасил бы уже погашенный
// refresh-токен.
export function SignOutMenuItem() {
  const [pending, startTransition] = useTransition();
  const busy = useRef(false);

  return (
    <DropdownMenuItem
      disabled={pending}
      onSelect={(e) => {
        e.preventDefault();
        if (busy.current) return;
        busy.current = true;
        startTransition(async () => {
          await signOutAction();
        });
      }}
    >
      <LogOut />
      {pending ? "Выходим…" : "Выход"}
    </DropdownMenuItem>
  );
}
