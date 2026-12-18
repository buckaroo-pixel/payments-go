"use client";

import Link from "next/link";
import { profileHref } from "@/entities/user/model/href";
import { MoreHorizontal, Settings, UserRound } from "lucide-react";
import { SignOutMenuItem } from "@/features/sign-out";
import { usePathname } from "next/navigation";
import type { Me } from "@/entities/user";
import { cn } from "cn";
import { UserAvatar } from "@/entities/avatar/ui/UserAvatar";
import { avatarCode } from "@/entities/avatar/model/urls";
import { Separator } from "@/shared/ui/separator";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/shared/ui/dropdown-menu";
import { activeHref, NAV_BY_ROLE, type Role } from "../model/nav";


export function Sidebar({
  role,
  me,
  className,
  onNavigate,
}: {
  role: Role;
  me: Me | null;
  className?: string;
  onNavigate?: () => void;
}) {
  const pathname = usePathname();
  const active = activeHref(pathname, role);

  return (
    <nav
      aria-label="Основная навигация"
      className={cn("flex w-[232px] shrink-0 flex-col gap-px bg-card px-3 pb-4 pt-3", className)}
    >
      {NAV_BY_ROLE[role].map((group) => (
        <div key={group.section} className="contents">
          <div className="px-2 pb-1.5 pt-3">
            <span className="block font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-brand/70">
              {group.section}
            </span>
          </div>
          {group.items.map((item) => {
            const on = item.href === active;
            const Icon = item.icon;
            return (
              <Link
                key={item.href}
                href={item.href}
                onClick={onNavigate}
                aria-current={on ? "page" : undefined}
                className={cn(
                  "flex h-11 items-center gap-2.5 rounded-md px-2.5 text-[14px] font-normal transition-colors",
                  on ? "bg-brand-soft text-brand" : "text-muted-foreground hover:bg-muted hover:text-foreground",
                )}
              >
                <Icon className={cn("size-4", on ? "text-brand" : "")} />
                {item.label}
              </Link>
            );
          })}
        </div>
      ))}

      <div className="flex-1" />
      <Separator className="mb-3" />
      {/* Весь блок профиля — одна кнопка меню: «Профиль» (публичный),
          «Настройки» и «Выход». */}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            aria-label="Меню профиля"
            className="flex w-full items-center gap-2.5 rounded-md px-1 py-1 text-left transition-colors hover:bg-muted data-[state=open]:bg-muted"
          >
            {me ? <UserAvatar userId={me.id} version={avatarCode(me.avatar)} frame={me.avatar.frame} /> : <span className="size-8 shrink-0 rounded bg-muted" />}
            <span className="flex min-w-0 flex-1 flex-col gap-0.5">
              {/* Только имя; не заполнено — ник. */}
              <span className="truncate font-mono text-[12.5px]">{me ? me.first_name || `@${me.nickname}` : ""}</span>
              <span className="truncate font-mono text-[11px] text-muted-foreground">
                {me?.dan ? `${me.dan.dan} дан` : me ? `${me.rank.kyu} кю` : null}
              </span>
            </span>
            <MoreHorizontal className="mr-1 size-4 shrink-0 text-muted-foreground" />
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent side="top" align="start" className="w-[208px]">
          <DropdownMenuItem asChild>
            <Link href={me ? profileHref(me.nickname) : "/profile"} onClick={onNavigate}>
              <UserRound />
              Профиль
            </Link>
          </DropdownMenuItem>
          <DropdownMenuItem asChild>
            <Link href="/profile" onClick={onNavigate}>
              <Settings />
              Настройки
            </Link>
          </DropdownMenuItem>
          <SignOutMenuItem />
        </DropdownMenuContent>
      </DropdownMenu>
    </nav>
  );
}
