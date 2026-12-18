"use client";

import { useState, useTransition } from "react";
import { toast } from "sonner";
import { changeUserRole } from "../api/change-role";
import { USER_ROLES, userRoleLabel, type UserRole } from "@/entities/user/model/admin-user";
import { Button } from "@/shared/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";

// Выбор роли в строке таблицы: сам выбор ничего не меняет, только
// открывает подтверждение — роль даёт доступ к мастерской/потокам, случайный
// клик не должен её менять. Свою строку админ не понижает (disabled).
export function RoleSelect({
  userId,
  nickname,
  role,
  isSelf,
}: {
  userId: number;
  nickname: string;
  role: UserRole;
  isSelf: boolean;
}) {
  const [pendingRole, setPendingRole] = useState<UserRole | null>(null);
  const [saving, startTransition] = useTransition();

  function confirm() {
    if (!pendingRole) return;
    const next = pendingRole;
    startTransition(async () => {
      const res = await changeUserRole(userId, next);
      if (res.error) {
        toast.error(res.error);
      } else {
        toast.success(`@${nickname} — ${userRoleLabel[next]}`, {
          description: "Новая роль применится у пользователя в течение 15 минут.",
        });
      }
      setPendingRole(null);
    });
  }

  return (
    <>
      <Select
        value={role}
        disabled={isSelf || saving}
        onValueChange={(v) => {
          if (v !== role) setPendingRole(v as UserRole);
        }}
      >
        <SelectTrigger size="sm" className="w-44 font-mono text-[12px]" aria-label={`Роль @${nickname}`}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {USER_ROLES.map((r) => (
            <SelectItem key={r} value={r} className="font-mono text-[12px]">
              {userRoleLabel[r]}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>

      <Dialog open={pendingRole !== null} onOpenChange={(open) => !open && !saving && setPendingRole(null)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle className="font-mono text-[16px] font-bold">Сменить роль?</DialogTitle>
            <DialogDescription>
              @{nickname}: {userRoleLabel[role]} → {pendingRole ? userRoleLabel[pendingRole] : ""}. У пользователя роль
              сменится при следующем обновлении сессии — в течение 15 минут, без повторного входа.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" disabled={saving} onClick={() => setPendingRole(null)}>
              Отмена
            </Button>
            <Button onClick={confirm} disabled={saving}>
              {saving ? "Меняем…" : "Сменить роль"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
