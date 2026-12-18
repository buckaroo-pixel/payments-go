"use client";

import Link from "next/link";
import { Copy, Mail } from "lucide-react";
import { cn } from "cn";
import { toast } from "sonner";
import { revokeInvite } from "../api/manage-invite";
import type { Invite, InviteFilter } from "@/entities/invite";
import type { Page } from "@/shared/api";
import { EmptyState } from "@/shared/ui";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";

function inviteStatus(invite: Invite): { label: string; revocable: boolean } {
  if (invite.redeemed_at) return { label: "Использовано", revocable: false };
  if (new Date(invite.expires_at) < new Date()) return { label: "Истекло", revocable: false };
  if (invite.multi_use && invite.max_uses !== null && invite.uses_count >= invite.max_uses) {
    return { label: "Лимит исчерпан", revocable: true };
  }
  return { label: "Ожидает", revocable: true };
}

// Приглашения курса страницей: по умолчанию только ждущие (их можно
// отозвать), «все» — история с погашенными и истёкшими. Число — total_count
// с сервера, не длина страницы.
export function InviteList({
  invites,
  courseId,
  filter,
}: {
  invites: Page<Invite>;
  courseId: number;
  filter: InviteFilter;
}) {
  const base = `/courses/${courseId}/roster`;
  const filterHref = (f: InviteFilter) => (f === "all" ? `${base}?invites=all` : base);

  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center justify-between gap-3">
        <span className="font-mono text-[11.5px] text-muted-foreground">
          {filter === "all" ? "всего" : "ждут ответа"}: <span className="text-foreground">{invites.total_count}</span>
        </span>
        <nav aria-label="Фильтр приглашений" className="flex gap-1 rounded-md bg-muted p-[3px]">
          {(["pending", "all"] as const).map((f) => (
            <Link
              key={f}
              href={filterHref(f)}
              className={cn(
                "rounded-sm px-3 py-1 font-mono text-[11.5px]",
                filter === f ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {f === "all" ? "все" : "ждущие"}
            </Link>
          ))}
        </nav>
      </div>

      {invites.items.length === 0 ? (
        <EmptyState
          icon={Mail}
          title={filter === "all" ? "Приглашений пока нет" : "Ждущих приглашений нет"}
          description={
            filter === "all"
              ? "Пригласите студента по email или создайте ссылку."
              : "Погашенные и истёкшие приглашения, если они есть, — во вкладке «все»."
          }
        />
      ) : (
        <ul className="flex flex-col gap-2">
          {invites.items.map((invite) => (
            <InviteRow key={invite.id} invite={invite} courseId={courseId} />
          ))}
        </ul>
      )}

      {invites.next_cursor && (
        <div className="mt-2 text-right">
          <Link
            href={`${base}?invites=${filter}&invites_cursor=${invites.next_cursor}`}
            className="text-sm text-brand hover:opacity-80"
          >
            Показать ещё →
          </Link>
        </div>
      )}
    </div>
  );
}

function InviteRow({ invite, courseId }: { invite: Invite; courseId: number }) {
  const status = inviteStatus(invite);

  async function handleRevoke() {
    try {
      await revokeInvite(invite.id, courseId);
      toast.success("Приглашение отозвано");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "не удалось отозвать приглашение");
    }
  }

  return (
    <li className="flex items-center justify-between gap-3 rounded-lg border border-border bg-surface px-4 py-3 text-sm">
      <span className="flex min-w-0 flex-col">
        <span className="truncate">{invite.email ?? (invite.multi_use ? "Многоразовая ссылка" : "Ссылка-приглашение")}</span>
        {invite.multi_use && (
          <span className="font-mono text-[11.5px] text-muted-foreground">
            записалось {invite.uses_count}
            {invite.max_uses !== null ? ` из ${invite.max_uses}` : ""} · до{" "}
            {new Date(invite.expires_at).toLocaleDateString("ru-RU", { day: "numeric", month: "long" })}
          </span>
        )}
      </span>
      <span className="flex shrink-0 items-center gap-3">
        {invite.multi_use && invite.token && status.label === "Ожидает" && (
          <Button
            type="button"
            variant="outline"
            size="icon"
            className="size-8"
            aria-label="Скопировать ссылку"
            onClick={async () => {
              try {
                await navigator.clipboard.writeText(`${window.location.origin}/invite/${invite.token}`);
                toast.success("Ссылка скопирована");
              } catch {
                toast.error("не удалось скопировать ссылку");
              }
            }}
          >
            <Copy className="size-3.5" />
          </Button>
        )}
        <Badge>{status.label}</Badge>
        {status.revocable && (
          <ConfirmDialog
            trigger={
              <Button type="button" variant="ghost" size="xs" className="text-danger hover:text-danger">
                Отозвать
              </Button>
            }
            title="Отозвать приглашение?"
            description="Ссылка перестанет работать. Уже записавшиеся останутся на курсе."
            confirmLabel="Отозвать"
            pendingLabel="Отзываем…"
            onConfirm={handleRevoke}
          />
        )}
      </span>
    </li>
  );
}
