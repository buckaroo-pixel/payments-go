"use client";

import { useLayoutEffect, useRef, useState, type ComponentType, type KeyboardEvent } from "react";
import { Bold, Code, Code2, FileText, Heading2, Italic, Link2, List, ListOrdered, Maximize2, Quote, Strikethrough } from "lucide-react";
import { cn } from "cn";
import {
  codeBlock,
  continueList,
  link,
  toggleLinePrefix,
  toggleNumbered,
  wrapSelection,
  type EditResult,
} from "@/shared/lib/markdown-edit";
import { Button } from "./button";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "./dialog";
import { Markdown } from "./Markdown";
import { Textarea } from "./textarea";
import { Tooltip, TooltipContent, TooltipTrigger } from "./tooltip";

type Mode = "edit" | "split" | "preview";

export interface MarkdownTemplate {
  label: string;
  text: string;
}

interface Action {
  id: string;
  label: string;
  hint?: string;
  icon: ComponentType<{ className?: string }>;
  run: (value: string, start: number, end: number) => EditResult;
}

const ACTIONS: Action[] = [
  { id: "h", label: "Заголовок", icon: Heading2, run: (v, s, e) => toggleLinePrefix(v, s, e, "## ") },
  { id: "b", label: "Жирный", hint: "Ctrl+B", icon: Bold, run: (v, s, e) => wrapSelection(v, s, e, "**") },
  { id: "i", label: "Курсив", hint: "Ctrl+I", icon: Italic, run: (v, s, e) => wrapSelection(v, s, e, "*") },
  { id: "s", label: "Зачёркнутый", icon: Strikethrough, run: (v, s, e) => wrapSelection(v, s, e, "~~") },
  { id: "c", label: "Код в строке", hint: "Ctrl+E", icon: Code, run: (v, s, e) => wrapSelection(v, s, e, "`", "`", "код") },
  { id: "cb", label: "Блок кода", icon: Code2, run: codeBlock },
  { id: "q", label: "Цитата", icon: Quote, run: (v, s, e) => toggleLinePrefix(v, s, e, "> ") },
  { id: "ul", label: "Список", icon: List, run: (v, s, e) => toggleLinePrefix(v, s, e, "- ") },
  { id: "ol", label: "Нумерованный список", icon: ListOrdered, run: toggleNumbered },
  { id: "a", label: "Ссылка", hint: "Ctrl+K", icon: Link2, run: link },
];

const SHORTCUTS: Record<string, string> = { b: "b", i: "i", e: "c", k: "a" };

const MODES: { id: Mode; label: string; wideOnly?: boolean }[] = [
  { id: "edit", label: "Текст" },
  { id: "split", label: "Рядом", wideOnly: true },
  { id: "preview", label: "Просмотр" },
];

// Единый редактор Markdown на всей платформе (профиль, условия задач, теория
// урока, описание курса, комментарии): панель форматирования с подсказками и
// горячими клавишами, продолжение списков по Enter, режимы «Текст / Рядом /
// Просмотр» (рядом — от md), счётчик символов, шаблоны разделов. Значение
// уходит в форму обычным полем name, как у Textarea. Неуправляемый
// (defaultValue) или управляемый (value + onValueChange).
//
// fill — редактор занимает всю высоту родителя (родитель — flex-колонка с
// ограниченной высотой), поле не растёт по тексту, а прокручивается внутри.
// expandable — кнопка «Развернуть» открывает тот же текст в большом окне.
export function MarkdownEditor({
  name,
  defaultValue = "",
  value: controlled,
  maxLength,
  placeholder,
  minRows = 8,
  required,
  templates = [],
  onValueChange,
  className,
  fill = false,
  expandable = false,
}: {
  name?: string;
  defaultValue?: string;
  value?: string;
  maxLength?: number;
  placeholder?: string;
  minRows?: number;
  required?: boolean;
  templates?: MarkdownTemplate[];
  onValueChange?: (value: string) => void;
  className?: string;
  fill?: boolean;
  expandable?: boolean;
}) {
  const [inner, setInner] = useState(defaultValue);
  const [expanded, setExpanded] = useState(false);
  const value = controlled ?? inner;
  const [mode, setMode] = useState<Mode>("edit");
  const areaRef = useRef<HTMLTextAreaElement>(null);
  const pendingSel = useRef<{ start: number; end: number } | null>(null);

  // Выделение возвращаем после перерисовки: React выставляет value заново и
  // сбрасывает каретку в конец.
  useLayoutEffect(() => {
    const sel = pendingSel.current;
    if (!sel || !areaRef.current) return;
    pendingSel.current = null;
    areaRef.current.focus();
    areaRef.current.setSelectionRange(sel.start, sel.end);
  }, [value]);

  function commit(next: string) {
    if (controlled === undefined) setInner(next);
    onValueChange?.(next);
  }

  // Шаблон в пустое поле вставляется целиком, в заполненное — дописывается в
  // конец: текст автора не теряется.
  function insertTemplate(text: string) {
    commit(value.trim() === "" ? text : `${value.trimEnd()}\n\n${text}`);
    setMode((m) => (m === "preview" ? "edit" : m));
  }

  function apply(result: EditResult) {
    if (maxLength !== undefined && result.value.length > maxLength && result.value.length > value.length) return;
    pendingSel.current = { start: result.start, end: result.end };
    commit(result.value);
  }

  function runAction(id: string) {
    const a = ACTIONS.find((x) => x.id === id);
    const el = areaRef.current;
    if (!a || !el) return;
    apply(a.run(value, el.selectionStart, el.selectionEnd));
  }

  function handleKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey) {
      const id = SHORTCUTS[e.key.toLowerCase()];
      if (id) {
        e.preventDefault();
        runAction(id);
        return;
      }
    }
    if (e.key === "Enter" && !e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey) {
      const el = e.currentTarget;
      if (el.selectionStart !== el.selectionEnd) return;
      const r = continueList(value, el.selectionStart);
      if (r) {
        e.preventDefault();
        apply(r);
      }
    }
  }

  const showEditor = mode !== "preview";
  const showPreview = mode !== "edit";
  const over = maxLength !== undefined && value.length > maxLength;
  const near = maxLength !== undefined && value.length > maxLength * 0.9;

  return (
    <div className={cn("flex flex-col overflow-hidden rounded-md border bg-card", fill && "min-h-0 flex-1", className)}>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/40 px-2 py-1.5">
        <div className="flex flex-wrap items-center gap-0.5" role="toolbar" aria-label="Форматирование">
          {ACTIONS.map((a) => (
            <Tooltip key={a.id}>
              <TooltipTrigger asChild>
                <button
                  type="button"
                  disabled={!showEditor}
                  // mousedown не должен уводить фокус из поля — иначе пропадёт выделение.
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => runAction(a.id)}
                  aria-label={a.label}
                  className="inline-flex size-7 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground disabled:pointer-events-none disabled:opacity-40"
                >
                  <a.icon className="size-4" />
                </button>
              </TooltipTrigger>
              <TooltipContent>{a.hint ? `${a.label} · ${a.hint}` : a.label}</TooltipContent>
            </Tooltip>
          ))}
          {templates.map((tpl) => (
            <Button
              key={tpl.label}
              type="button"
              variant="ghost"
              size="xs"
              className="ml-1 gap-1.5 font-mono"
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => insertTemplate(tpl.text)}
            >
              <FileText className="size-3.5" />
              {tpl.label}
            </Button>
          ))}
        </div>
        <div className="flex items-center gap-1.5">
        {expandable && (
          <Tooltip>
            <TooltipTrigger asChild>
              <button
                type="button"
                onClick={() => setExpanded(true)}
                aria-label="Развернуть редактор"
                className="inline-flex size-7 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
              >
                <Maximize2 className="size-4" />
              </button>
            </TooltipTrigger>
            <TooltipContent>Развернуть</TooltipContent>
          </Tooltip>
        )}
        <div role="tablist" aria-label="Режим редактора" className="flex gap-0.5 rounded-md bg-muted p-[3px]">
          {MODES.map((m) => (
            <button
              key={m.id}
              type="button"
              role="tab"
              aria-selected={mode === m.id}
              onClick={() => setMode(m.id)}
              className={cn(
                "rounded-sm px-2.5 py-1 font-mono text-[11.5px]",
                m.wideOnly && "hidden md:block",
                mode === m.id ? "bg-background text-foreground" : "text-muted-foreground hover:text-foreground",
              )}
            >
              {m.label}
            </button>
          ))}
        </div>
        </div>
      </div>

      <div className={cn("grid min-h-0", fill && "flex-1 grid-rows-[minmax(0,1fr)]", mode === "split" ? "md:grid-cols-2 md:divide-x" : "grid-cols-1")}>
        {/* Поле всегда в DOM — значение уходит в форму и в режиме просмотра. */}
        <Textarea
          ref={areaRef}
          name={name}
          value={value}
          onChange={(e) => commit(e.target.value)}
          onKeyDown={handleKeyDown}
          rows={minRows}
          required={required}
          maxLength={maxLength}
          placeholder={placeholder}
          className={cn(
            fill ? "h-full! max-h-none! min-h-24! field-sizing-fixed! overflow-y-auto" : "max-h-[28rem]",
            "resize-none rounded-none border-0 bg-transparent font-mono text-[12.5px] leading-relaxed shadow-none focus:border-0 kbd:ring-0 dark:bg-transparent",
            !showEditor && "hidden",
          )}
        />
        {showPreview && (
          <div className={cn("min-h-24 overflow-y-auto p-4", fill ? "max-h-none" : "max-h-[28rem]")}>
            {value.trim() ? (
              <Markdown>{value}</Markdown>
            ) : (
              <p className="text-[13px] text-muted-foreground">Пока пусто — напишите текст, он появится здесь.</p>
            )}
          </div>
        )}
      </div>

      <div className="flex items-center justify-between gap-3 border-t bg-muted/40 px-3 py-1.5 font-mono text-[11px] text-muted-foreground">
        <span>Markdown: **жирный**, *курсив*, `код`, списки, ссылки. HTML не выполняется.</span>
        {maxLength !== undefined && (
          <span className={cn(over ? "text-destructive" : near && "text-state")}>
            {value.length} / {maxLength}
          </span>
        )}
      </div>
      {expandable && (
        <Dialog open={expanded} onOpenChange={setExpanded}>
          <DialogContent className="flex h-[min(90dvh,48rem)] max-w-5xl flex-col gap-3 sm:max-w-5xl">
            <DialogTitle className="font-mono text-base">Редактор</DialogTitle>
            <DialogDescription className="sr-only">Увеличенное поле ввода; текст сохраняется в форме.</DialogDescription>
            <MarkdownEditor
              value={value}
              onValueChange={commit}
              maxLength={maxLength}
              placeholder={placeholder}
              templates={templates}
              fill
            />
          </DialogContent>
        </Dialog>
      )}
    </div>
  );
}
