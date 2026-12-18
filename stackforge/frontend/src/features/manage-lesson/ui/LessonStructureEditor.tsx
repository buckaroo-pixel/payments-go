"use client";

import { useId, useOptimistic, useState, useTransition } from "react";
import Link from "next/link";
import { Copy, Eye, EyeOff, FolderInput, GripVertical, MoreHorizontal, Pencil, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type Announcements,
  type DragEndEvent,
} from "@dnd-kit/core";
import { SortableContext, arrayMove, sortableKeyboardCoordinates, useSortable, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { restrictToParentElement, restrictToVerticalAxis } from "@dnd-kit/modifiers";
import { CSS } from "@dnd-kit/utilities";
import { cn } from "cn";
import { applyStructure, createModule, deleteModule, duplicateLesson, publishLesson, renameModule, unpublishLesson } from "../api/manage-lesson";
import type { LessonModule, LessonState } from "@/entities/lesson";
import { groupLessonsByModule } from "@/entities/lesson/model/sections";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { ConfirmDialog } from "@/shared/ui/ConfirmDialog";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/shared/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/shared/ui/dropdown-menu";
import { Input } from "@/shared/ui/input";

interface Item {
  id: number;
  title: string;
  state: LessonState;
  module_id: number | null;
}

interface Structure {
  lessons: Item[];
  modules: LessonModule[];
}

const NO_MODULE = "none";

// Структура курса для автора: уроки в порядке прохождения, сгруппированные по
// разделам (разделы необязательны — курс без них выглядит просто списком).
// Урок перетаскивается за ручку мышью, касанием или с клавиатуры (пробел —
// взять, стрелки — двигать); брошенный урок попадает в раздел урока выше (на
// самом верху — в раздел урока ниже), а в нужный раздел его можно отправить из
// меню «⋯». Любое изменение уходит на сервер целиком и сразу показывается
// (useOptimistic); на ошибке (в том числе 409 «состав изменился») порядок сам
// откатывается к серверному, причина — тостом. Пока запрос идёт, новая правка не
// начинается — правки не накладываются друг на друга.
export function LessonStructureEditor({ courseId, lessons, modules }: { courseId: number; lessons: Item[]; modules: LessonModule[] }) {
  const [structure, setOptimistic] = useOptimistic<Structure, Structure>({ lessons, modules }, (_current, next) => next);
  const [pending, startTransition] = useTransition();
  const [moduleDialog, setModuleDialog] = useState<{ target: LessonModule | null } | null>(null);
  const [moduleToDelete, setModuleToDelete] = useState<LessonModule | null>(null);
  const dndId = useId();
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const items = structure.lessons;
  const hasModules = structure.modules.length > 0;
  const sections = groupLessonsByModule(items, structure.modules);
  const shownModuleIds = new Set(sections.flatMap((s) => (s.module ? [s.module.id] : [])));
  const emptyModules = structure.modules.filter((m) => !shownModuleIds.has(m.id));

  const title = (id: string | number) => items.find((l) => l.id === id)?.title ?? "";
  const place = (id: string | number) => items.findIndex((l) => l.id === id) + 1;
  const announcements: Announcements = {
    onDragStart: ({ active }) => `Урок «${title(active.id)}» взят, сейчас он ${place(active.id)}-й из ${items.length}.`,
    onDragOver: ({ active, over }) => (over ? `Урок «${title(active.id)}» над местом ${place(over.id)}.` : undefined),
    onDragEnd: ({ active, over }) =>
      over ? `Урок «${title(active.id)}» положен на место ${place(over.id)}.` : `Урок «${title(active.id)}» возвращён.`,
    onDragCancel: ({ active }) => `Перемещение отменено, урок «${title(active.id)}» на прежнем месте.`,
  };

  // commit показывает новую структуру сразу и отправляет её на сервер.
  function commit(next: Structure) {
    startTransition(async () => {
      setOptimistic(next);
      const res = await applyStructure(
        courseId,
        next.lessons.map((l) => ({ id: l.id, module_id: l.module_id })),
        next.modules.map((m) => m.id),
      );
      if (res.error) toast.error(res.error);
    });
  }

  function onDragEnd({ active, over }: DragEndEvent) {
    if (!over || active.id === over.id || pending) return;
    const from = items.findIndex((l) => l.id === active.id);
    const to = items.findIndex((l) => l.id === over.id);
    if (from < 0 || to < 0) return;
    const moved = arrayMove(items, from, to);
    if (hasModules) {
      const at = moved.findIndex((l) => l.id === active.id);
      const neighbour = moved[at - 1] ?? moved[at + 1];
      moved[at] = { ...moved[at], module_id: neighbour?.module_id ?? null };
    }
    commit({ ...structure, lessons: moved });
  }

  // moveToModule отправляет урок в конец раздела (или в конец курса, если
  // раздела нет). Пустой раздел встаёт после уроков предыдущих разделов.
  function moveToModule(lessonId: number, moduleId: number | null) {
    const lesson = items.find((l) => l.id === lessonId);
    if (!lesson || lesson.module_id === moduleId) return;
    const rest = items.filter((l) => l.id !== lessonId);
    let at = rest.length;
    if (moduleId !== null) {
      const lastInModule = rest.map((l) => l.module_id).lastIndexOf(moduleId);
      if (lastInModule >= 0) at = lastInModule + 1;
      else {
        const order = structure.modules.map((m) => m.id);
        const before = new Set(order.slice(0, order.indexOf(moduleId)));
        const lastBefore = rest.reduce((acc, l, i) => (l.module_id !== null && before.has(l.module_id) ? i : acc), -1);
        at = lastBefore + 1;
      }
    }
    rest.splice(at, 0, { ...lesson, module_id: moduleId });
    commit({ ...structure, lessons: rest });
  }

  function duplicate(lessonId: number) {
    startTransition(async () => {
      const res = await duplicateLesson(lessonId, courseId);
      if (res.error) toast.error(res.error);
      else toast.success("Копия урока создана черновиком — откройте её и доработайте");
    });
  }

  function toggleState(lesson: Item) {
    startTransition(async () => {
      const publishing = lesson.state === "draft";
      const res = await (publishing ? publishLesson : unpublishLesson)(lesson.id, courseId);
      if (res.error) toast.error(res.error);
      else toast.success(publishing ? "Урок опубликован — студенты его видят" : "Урок скрыт от студентов");
    });
  }

  const rows: React.ReactNode[] = [];
  let counter = 0;
  for (const section of sections) {
    if (hasModules) {
      const sectionModule = section.module;
      rows.push(
        sectionModule ? (
          <ModuleHeader
            key={`m-${sectionModule.id}-${section.lessons[0].id}`}
            target={sectionModule}
            disabled={pending}
            onRename={() => setModuleDialog({ target: sectionModule })}
            onDelete={() => setModuleToDelete(sectionModule)}
          />
        ) : (
          <li
            key={`none-${section.lessons[0].id}`}
            className="px-1 pb-0.5 pt-2 font-mono text-[11.5px] uppercase tracking-[0.1em] text-muted-foreground"
          >
            Без раздела
          </li>
        ),
      );
    }
    for (const lesson of section.lessons) {
      counter += 1;
      rows.push(
        <SortableLesson
          key={lesson.id}
          lesson={lesson}
          index={counter}
          disabled={pending}
          modules={structure.modules}
          onDuplicate={() => duplicate(lesson.id)}
          onToggleState={() => toggleState(lesson)}
          onMove={(moduleId) => moveToModule(lesson.id, moduleId)}
        />,
      );
    }
  }
  for (const m of emptyModules) {
    rows.push(
      <ModuleHeader
        key={`m-${m.id}-empty`}
        target={m}
        empty
        disabled={pending}
        onRename={() => setModuleDialog({ target: m })}
        onDelete={() => setModuleToDelete(m)}
      />,
    );
  }

  return (
    <div className="mb-4 flex flex-col gap-3">
      <DndContext
        id={dndId}
        sensors={sensors}
        collisionDetection={closestCenter}
        modifiers={[restrictToVerticalAxis, restrictToParentElement]}
        accessibility={{
          announcements,
          screenReaderInstructions: {
            draggable: "Чтобы переставить урок, нажмите пробел, двигайте стрелками вверх и вниз, снова пробел — положить, Escape — отмена.",
          },
        }}
        onDragEnd={onDragEnd}
      >
        <SortableContext items={items.map((l) => l.id)} strategy={verticalListSortingStrategy}>
          <ol className={cn("flex flex-col gap-2", pending && "opacity-70")}>{rows}</ol>
        </SortableContext>
      </DndContext>

      <Button
        type="button"
        variant="outline"
        size="sm"
        className="w-fit gap-1.5"
        disabled={pending}
        onClick={() => setModuleDialog({ target: null })}
      >
        <Plus aria-hidden />
        Добавить раздел
      </Button>

      <ModuleDialog
        state={moduleDialog}
        onClose={() => setModuleDialog(null)}
        onSubmit={async (target, name) => {
          const res = target ? await renameModule(target.id, courseId, name) : await createModule(courseId, name);
          if (res.error) {
            toast.error(res.error);
            return false;
          }
          return true;
        }}
      />
      <ConfirmDialog
        open={moduleToDelete !== null}
        onOpenChange={(open) => !open && setModuleToDelete(null)}
        title={`Удалить раздел «${moduleToDelete?.title ?? ""}»?`}
        description="Сам раздел исчезнет, а его уроки останутся в курсе без раздела."
        confirmLabel="Удалить раздел"
        pendingLabel="Удаляем…"
        onConfirm={async () => {
          if (!moduleToDelete) return;
          const res = await deleteModule(moduleToDelete.id, courseId);
          if (res.error) {
            toast.error(res.error);
            throw new Error(res.error);
          }
        }}
      />
    </div>
  );
}

function ModuleHeader({
  target,
  empty,
  disabled,
  onRename,
  onDelete,
}: {
  target: LessonModule;
  empty?: boolean;
  disabled: boolean;
  onRename: () => void;
  onDelete: () => void;
}) {
  return (
    <li className="flex items-center gap-1 pb-0.5 pt-2">
      <h3 className="min-w-0 flex-1 truncate font-mono text-[13px] font-bold uppercase tracking-[0.08em] text-brand">
        {target.title}
        {empty && <span className="ml-2 font-normal normal-case tracking-normal text-muted-foreground">пока без уроков</span>}
      </h3>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="size-8"
        aria-label={`Переименовать раздел «${target.title}»`}
        disabled={disabled}
        onClick={onRename}
      >
        <Pencil aria-hidden />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="size-8"
        aria-label={`Удалить раздел «${target.title}»`}
        disabled={disabled}
        onClick={onDelete}
      >
        <Trash2 aria-hidden />
      </Button>
    </li>
  );
}

function SortableLesson({
  lesson,
  index,
  disabled,
  modules,
  onDuplicate,
  onToggleState,
  onMove,
}: {
  lesson: Item;
  index: number;
  disabled: boolean;
  modules: LessonModule[];
  onDuplicate: () => void;
  onToggleState: () => void;
  onMove: (moduleId: number | null) => void;
}) {
  const { attributes, listeners, setNodeRef, setActivatorNodeRef, transform, transition, isDragging } = useSortable({ id: lesson.id, disabled });
  const isDraft = lesson.state === "draft";
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cn("flex items-center gap-1 rounded-lg border border-border bg-surface", isDragging && "relative z-10 border-brand bg-brand-soft")}
    >
      <button
        type="button"
        ref={setActivatorNodeRef}
        aria-label={`Переместить урок «${lesson.title}»`}
        disabled={disabled}
        className="flex h-full cursor-grab touch-none items-center self-stretch px-3 text-muted-foreground hover:text-foreground disabled:cursor-default disabled:opacity-50 kbd:ring-[3px] kbd:ring-ring active:cursor-grabbing"
        {...attributes}
        {...listeners}
      >
        <GripVertical className="size-4" aria-hidden />
      </button>
      {/* редактирование — тот же мастер, что и создание (см.
          widgets/lesson-constructor): один путь авторства. */}
      <Link href={`/admin/constructor?lessonId=${lesson.id}`} className="flex min-w-0 flex-1 items-center gap-3 py-3 hover:text-brand">
        <span className="w-6 shrink-0 font-mono text-[13px] text-muted-foreground">{index}</span>
        <span className="truncate">{lesson.title}</span>
        {isDraft && (
          <Badge variant="outline" className="shrink-0 border-state/50 font-mono text-[11px] font-normal text-state">
            черновик
          </Badge>
        )}
      </Link>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" variant="ghost" size="icon" className="mr-1" aria-label={`Действия с уроком «${lesson.title}»`} disabled={disabled}>
            <MoreHorizontal aria-hidden />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={onToggleState}>
            {isDraft ? <Eye aria-hidden /> : <EyeOff aria-hidden />}
            {isDraft ? "Опубликовать" : "Скрыть от студентов"}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={onDuplicate}>
            <Copy aria-hidden />
            Дублировать
          </DropdownMenuItem>
          {modules.length > 0 && (
            <DropdownMenuSub>
              <DropdownMenuSubTrigger>
                <FolderInput aria-hidden />В раздел
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent>
                <DropdownMenuRadioGroup
                  value={lesson.module_id === null ? NO_MODULE : String(lesson.module_id)}
                  onValueChange={(v) => onMove(v === NO_MODULE ? null : Number(v))}
                >
                  <DropdownMenuRadioItem value={NO_MODULE}>Без раздела</DropdownMenuRadioItem>
                  {modules.map((m) => (
                    <DropdownMenuRadioItem key={m.id} value={String(m.id)}>
                      {m.title}
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
              </DropdownMenuSubContent>
            </DropdownMenuSub>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    </li>
  );
}

// ModuleDialog — создание (target === null) и переименование раздела.
function ModuleDialog({
  state,
  onClose,
  onSubmit,
}: {
  state: { target: LessonModule | null } | null;
  onClose: () => void;
  onSubmit: (target: LessonModule | null, name: string) => Promise<boolean>;
}) {
  return (
    <Dialog open={state !== null} onOpenChange={(open) => !open && onClose()}>
      {state && <ModuleDialogBody key={state.target?.id ?? "new"} target={state.target} onClose={onClose} onSubmit={onSubmit} />}
    </Dialog>
  );
}

function ModuleDialogBody({
  target,
  onClose,
  onSubmit,
}: {
  target: LessonModule | null;
  onClose: () => void;
  onSubmit: (target: LessonModule | null, name: string) => Promise<boolean>;
}) {
  const [name, setName] = useState(target?.title ?? "");
  const [pending, startTransition] = useTransition();
  const submit = () =>
    startTransition(async () => {
      if (await onSubmit(target, name.trim())) onClose();
    });
  return (
    <DialogContent>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (name.trim() && !pending) submit();
        }}
        className="flex flex-col gap-4"
      >
        <DialogHeader>
          <DialogTitle>{target ? "Переименовать раздел" : "Новый раздел"}</DialogTitle>
        </DialogHeader>
        <Input
          autoFocus
          aria-label="Название раздела"
          placeholder="Например, «Основы»"
          maxLength={120}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <DialogFooter>
          <Button type="button" variant="outline" disabled={pending} onClick={onClose}>
            Отмена
          </Button>
          <Button type="submit" disabled={pending || !name.trim()}>
            {pending ? "Сохраняем…" : target ? "Сохранить" : "Создать"}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  );
}
