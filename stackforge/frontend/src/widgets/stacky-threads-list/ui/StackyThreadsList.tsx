"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { ListChecks, Menu, MoreHorizontal, PanelLeftClose, PanelLeftOpen, Pencil, Pin, PinOff, SquareCheck, Trash2, X } from "lucide-react";
import { toast } from "sonner";
import { cn } from "cn";
import { StackyAvatar } from "@/shared/ui";
import { usePersistentFlag } from "@/shared/lib";
import { Button } from "@/shared/ui/button";
import { Checkbox } from "@/shared/ui/checkbox";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/shared/ui/tooltip";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/shared/ui/dropdown-menu";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/shared/ui/sheet";
import { NewThreadLink, RenameThreadForm, deleteThreadsAction, setThreadsPinnedAction } from "@/features/manage-assistant-thread";
import type { AssistantThread } from "@/entities/assistant-thread";

// Сегодня — время, иначе дата: короткая метка последней активности треда,
// без отдельного relative-time пакета (нигде в проекте такого ещё нет).
function formatActivity(iso: string): string {
  const d = new Date(iso);
  const now = new Date();
  const sameDay = d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
  return sameDay
    ? d.toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" })
    : d.toLocaleDateString("ru-RU", { day: "2-digit", month: "2-digit" });
}

// Группа по дате последней активности: календарные дни в часовом поясе
// браузера, «Сегодня»/«Вчера», затем скользящие окна 7 и 30 дней.
function dateGroup(iso: string): string {
  const startOfDay = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const days = Math.round((startOfDay(new Date()) - startOfDay(new Date(iso))) / 86_400_000);
  if (days <= 0) return "Сегодня";
  if (days === 1) return "Вчера";
  if (days < 7) return "Последние 7 дней";
  if (days < 30) return "Последние 30 дней";
  return "Ранее";
}

// Закреплённые — отдельная группа сверху; остальные (уже отсортированы по
// активности) группируются по дате подряд.
const PINNED_LABEL = "Закреплённые";

function groupThreads(threads: AssistantThread[]): { label: string; items: AssistantThread[] }[] {
  const groups: { label: string; items: AssistantThread[] }[] = [];
  const pinned = threads.filter((t) => t.pinned);
  if (pinned.length > 0) groups.push({ label: PINNED_LABEL, items: pinned });
  for (const t of threads) {
    if (t.pinned) continue;
    const label = dateGroup(t.updated_at);
    const last = groups[groups.length - 1];
    if (last?.label === label) last.items.push(t);
    else groups.push({ label, items: [t] });
  }
  return groups;
}

// Рейка тредов Stacky: живёт в app/(app)/stacky/layout.tsx — тот же
// компонент не перемонтируется при переходе между /stacky/[threadId], чтобы
// страница не перезагружалась целиком. Источник истины — пропс threads от
// сервера (он обновляется через revalidatePath при создании треда и через
// router.refresh() после ответа Stacky/удаления), а локальные правки
// (переименование, удаление) хранятся поверх него «наложением»: так
// оптимистичное изменение видно сразу и не теряется при перерисовке, а новые
// данные сервера (новый тред, автозаголовок, порядок по активности) доходят
// до списка. Фиксированные 280px (w-70) на lg+, ниже lg — шторка.
export function StackyThreadsList({ threads: serverThreads }: { threads: AssistantThread[] }) {
  const [deleted, setDeleted] = useState<ReadonlySet<number>>(() => new Set());
  const [renamed, setRenamed] = useState<Record<number, { title: string; updated_at: string }>>({});

  const [pinnedOv, setPinnedOv] = useState<Record<number, boolean>>({});

  const threads = useMemo(
    () =>
      serverThreads
        .filter((t) => !deleted.has(t.id))
        .map((t) => {
          const withPin = t.id in pinnedOv ? { ...t, pinned: pinnedOv[t.id] } : t;
          return renamed[t.id] ? { ...withPin, ...renamed[t.id] } : withPin;
        })
        .sort((x, y) => Number(y.pinned) - Number(x.pinned) || y.updated_at.localeCompare(x.updated_at)),
    [serverThreads, deleted, renamed, pinnedOv],
  );

  const [sheetOpen, setSheetOpen] = useState(false);
  // Рейку можно свернуть до узкой полосы (выбор запоминается в браузере).
  const [collapsed, setCollapsed] = usePersistentFlag("stacky:rail-collapsed");
  const pathname = usePathname();
  const router = useRouter();

  function handleRenamed(id: number, title: string) {
    setRenamed((prev) => ({ ...prev, [id]: { title, updated_at: new Date().toISOString() } }));
  }

  function handleDeletedMany(ids: number[]) {
    if (ids.length === 0) return;
    setDeleted((prev) => new Set([...prev, ...ids]));
    // Удалён именно открытый тред — показывать дальше нечего, уводим на общий
    // экран Stacky. Для чужого треда остаёмся на месте.
    if (ids.some((id) => pathname === `/stacky/${id}`)) {
      router.replace("/stacky");
    }
    // Свежий список с сервера: подтверждает удаление и подтягивает остальное.
    router.refresh();
  }

  // Закрепление одного или нескольких: сразу в списке, на сервер — следом одним
  // запросом; что сервер не подтвердил — откатываем.
  async function handlePinnedMany(ids: number[], pinned: boolean) {
    if (ids.length === 0) return;
    setPinnedOv((prev) => ({ ...prev, ...Object.fromEntries(ids.map((id) => [id, pinned])) }));
    const result = await setThreadsPinnedAction(ids, pinned);
    if (result.error) toast.error(result.error);
    const failed = ids.filter((id) => !result.changed.includes(id));
    if (failed.length > 0) {
      setPinnedOv((prev) => ({ ...prev, ...Object.fromEntries(failed.map((id) => [id, !pinned])) }));
    }
    router.refresh();
  }

  return (
    <>
      <div className={cn("hidden h-full shrink-0 flex-col border-r lg:flex", collapsed ? "w-12" : "w-70")}>
        {collapsed ? (
          <CollapsedRail onExpand={() => setCollapsed(false)} />
        ) : (
          <ThreadsPanel
            threads={threads}
            pathname={pathname}
            onRenamed={handleRenamed}
            onPinned={handlePinnedMany}
            onDeletedMany={handleDeletedMany}
            onCollapse={() => setCollapsed(true)}
          />
        )}
      </div>
      <div className="border-b bg-card p-2 lg:hidden">
        <Sheet open={sheetOpen} onOpenChange={setSheetOpen}>
          <SheetTrigger asChild>
            <Button variant="outline" size="sm" className="gap-2">
              <Menu />
              Чаты
            </Button>
          </SheetTrigger>
          <SheetContent side="left" className="flex w-70 flex-col p-0">
            <SheetHeader className="sr-only">
              <SheetTitle>Чаты со Stacky</SheetTitle>
            </SheetHeader>
            <ThreadsPanel
              threads={threads}
              pathname={pathname}
              onRenamed={handleRenamed}
              onPinned={handlePinnedMany}
              onDeletedMany={handleDeletedMany}
              onNavigate={() => setSheetOpen(false)}
            />
          </SheetContent>
        </Sheet>
      </div>
    </>
  );
}

// Шапка рейки (обычная и свёрнутая) — одной высоты и с одним выравниванием.
const RAIL_HEADER = "flex h-[57px] shrink-0 items-center gap-1 border-b px-3";

// Свёрнутая рейка: развернуть и начать новый чат.
function CollapsedRail({ onExpand }: { onExpand: () => void }) {
  return (
    <div className="flex flex-col">
      {/* Шапка той же высоты и с тем же выравниванием, что у развёрнутой рейки:
          кнопка не прыгает по вертикали при сворачивании. */}
      <div className={RAIL_HEADER + " justify-center"}>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-8 text-muted-foreground hover:text-foreground"
              onClick={onExpand}
              aria-label="Показать список чатов"
            >
              <PanelLeftOpen className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent side="right">Показать список чатов</TooltipContent>
        </Tooltip>
      </div>
      <div className="flex justify-center p-2">
        <NewThreadLink />
      </div>
    </div>
  );
}

function ThreadsPanel({
  threads,
  pathname,
  onRenamed,
  onPinned,
  onDeletedMany,
  onNavigate,
  onCollapse,
}: {
  threads: AssistantThread[];
  pathname: string;
  onRenamed: (id: number, title: string) => void;
  onPinned: (ids: number[], pinned: boolean) => void;
  onDeletedMany: (ids: number[]) => void;
  onNavigate?: () => void;
  // Есть только у рейки на широком экране; в шторке сворачивать нечего.
  onCollapse?: () => void;
}) {
  const [editingId, setEditingId] = useState<number | null>(null);
  const [selecting, setSelecting] = useState(false);
  const [selected, setSelected] = useState<ReadonlySet<number>>(() => new Set());
  // Чаты, ожидающие подтверждения удаления (одиночное из меню или выбранные).
  const [deleteIds, setDeleteIds] = useState<number[] | null>(null);

  const groups = useMemo(() => groupThreads(threads), [threads]);
  // Выбранные, которых уже нет в списке (удалили в другом месте), не считаем.
  const chosen = threads.filter((t) => selected.has(t.id));
  const allPinned = chosen.length > 0 && chosen.every((t) => t.pinned);

  function exitSelecting() {
    setSelecting(false);
    setSelected(new Set());
  }

  function toggle(id: number) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  // «Мульти-выбор» из меню строки: включает режим с этим чатом уже отмеченным.
  function startSelectingWith(id: number) {
    setSelecting(true);
    setSelected(new Set([id]));
  }

  async function confirmDelete() {
    const ids = deleteIds ?? [];
    const result = await deleteThreadsAction(ids);
    if (result.error) toast.error(result.error);
    onDeletedMany(result.deleted);
    exitSelecting();
  }

  return (
    <div className="flex h-full flex-col">
      <ConfirmDialog
        open={deleteIds !== null}
        onOpenChange={(o) => !o && setDeleteIds(null)}
        title={deleteIds && deleteIds.length > 1 ? `Удалить чаты (${deleteIds.length})?` : "Удалить чат?"}
        description="Чат и вся переписка в нём будут удалены без возможности восстановления."
        confirmLabel="Удалить"
        pendingLabel="Удаляем…"
        onConfirm={confirmDelete}
      />
      <div className={RAIL_HEADER}>
        {selecting ? (
          <>
            <span className="min-w-0 flex-1 truncate font-mono text-[13px] text-foreground">
              {chosen.length > 0 ? `Выбрано: ${chosen.length}` : "Выберите чаты"}
            </span>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-8 shrink-0 text-muted-foreground hover:text-foreground"
              onClick={exitSelecting}
              aria-label="Отменить выбор"
              title="Отменить выбор"
            >
              <X className="size-4" />
            </Button>
          </>
        ) : (
          <>
            {threads.length > 0 && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-8 shrink-0 text-muted-foreground hover:text-foreground"
                    onClick={() => setSelecting(true)}
                    aria-label="Мульти-выбор"
                  >
                    <ListChecks className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>Мульти-выбор</TooltipContent>
              </Tooltip>
            )}
            <NewThreadLink onNavigate={onNavigate} />
            <div className="flex-1" />
            {onCollapse && (
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="size-8 shrink-0 text-muted-foreground hover:text-foreground"
                    onClick={onCollapse}
                    aria-label="Свернуть список чатов"
                  >
                    <PanelLeftClose className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>Свернуть список чатов</TooltipContent>
              </Tooltip>
            )}
          </>
        )}
      </div>
      <div className="flex-1 overflow-y-auto">
        {threads.length === 0 ? (
          <div className="flex flex-col items-center gap-3 px-6 py-12 text-center">
            <StackyAvatar size={40} />
            <div className="flex flex-col gap-1">
              <p className="text-sm font-medium text-foreground">Пока нет ни одного чата</p>
              <p className="text-sm text-muted-foreground">
                Задайте первый вопрос — Stacky поможет разобраться в теме или в самой платформе.
              </p>
            </div>
          </div>
        ) : (
          <div className="flex flex-col gap-3 p-2">
            {groups.map((g) => (
              <section key={g.label} className="flex flex-col gap-0.5">
                <div className="flex h-6 items-center justify-between px-2">
                  <h3 className="font-mono text-[10.5px] uppercase tracking-wide text-muted-foreground">{g.label}</h3>
                </div>
                <ul className="flex flex-col gap-0.5">
                  {g.items.map((t) => {
                    const href = `/stacky/${t.id}`;
                    const active = pathname === href;
                    const checked = selected.has(t.id);
                    return (
                      <li key={t.id} className="group">
                        {editingId === t.id ? (
                          <RenameThreadForm
                            threadId={t.id}
                            initialTitle={t.title}
                            onRenamed={(title) => {
                              onRenamed(t.id, title);
                              setEditingId(null);
                            }}
                            onCancel={() => setEditingId(null)}
                          />
                        ) : selecting ? (
                          <label
                            className={cn(
                              "flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm",
                              checked ? "bg-brand-soft text-brand" : "hover:bg-muted",
                            )}
                          >
                            <Checkbox checked={checked} onCheckedChange={() => toggle(t.id)} aria-label={t.title} />
                            <span className="min-w-0 flex-1 truncate">{t.title}</span>
                            <span className="shrink-0 font-mono text-[10.5px] text-muted-foreground">
                              {formatActivity(t.updated_at)}
                            </span>
                          </label>
                        ) : (
                          <div
                            className={cn(
                              "flex items-center gap-1 rounded-md px-2 py-1.5 text-sm",
                              active ? "bg-brand-soft text-brand" : "hover:bg-muted",
                            )}
                          >
                            <Link href={href} onClick={onNavigate} className="flex min-w-0 flex-1 items-baseline gap-2">
                              <span className="min-w-0 flex-1 truncate">{t.title}</span>
                              <span className="shrink-0 font-mono text-[10.5px] text-muted-foreground">
                                {formatActivity(t.updated_at)}
                              </span>
                            </Link>
                            <DropdownMenu>
                              <DropdownMenuTrigger asChild>
                                <button
                                  type="button"
                                  aria-label="Действия с чатом"
                                  className="shrink-0 rounded-sm p-0.5 text-muted-foreground hover:text-foreground data-[state=open]:opacity-100 kbd:opacity-100 [@media(hover:hover)]:opacity-0 [@media(hover:hover)]:group-hover:opacity-100"
                                >
                                  <MoreHorizontal className="size-4" />
                                </button>
                              </DropdownMenuTrigger>
                              <DropdownMenuContent align="end" className="w-48">
                                <DropdownMenuItem onSelect={() => onPinned([t.id], !t.pinned)}>
                                  {t.pinned ? <PinOff /> : <Pin />}
                                  {t.pinned ? "Открепить" : "Закрепить"}
                                </DropdownMenuItem>
                                <DropdownMenuItem onSelect={() => setEditingId(t.id)}>
                                  <Pencil />
                                  Переименовать
                                </DropdownMenuItem>
                                <DropdownMenuItem onSelect={() => startSelectingWith(t.id)}>
                                  <SquareCheck />
                                  Мульти-выбор
                                </DropdownMenuItem>
                                <DropdownMenuSeparator />
                                <DropdownMenuItem variant="destructive" onSelect={() => setDeleteIds([t.id])}>
                                  <Trash2 />
                                  Удалить
                                </DropdownMenuItem>
                              </DropdownMenuContent>
                            </DropdownMenu>
                          </div>
                        )}
                      </li>
                    );
                  })}
                </ul>
              </section>
            ))}
          </div>
        )}
      </div>
      {selecting && (
        <div className="flex items-center gap-2 border-t p-3">
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="flex-1 gap-1.5"
            disabled={chosen.length === 0}
            onClick={() => {
              onPinned(
                chosen.map((t) => t.id),
                !allPinned,
              );
              exitSelecting();
            }}
          >
            {allPinned ? <PinOff /> : <Pin />}
            {allPinned ? "Открепить" : "Закрепить"}
          </Button>
          <Button
            type="button"
            variant="destructive"
            size="sm"
            className="flex-1 gap-1.5"
            disabled={chosen.length === 0}
            onClick={() => setDeleteIds(chosen.map((t) => t.id))}
          >
            <Trash2 />
            Удалить
          </Button>
        </div>
      )}
    </div>
  );
}
