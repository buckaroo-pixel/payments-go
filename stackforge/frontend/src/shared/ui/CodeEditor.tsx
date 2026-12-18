"use client";

import { useEffect, useRef } from "react";
import Editor, { type OnMount } from "@monaco-editor/react";
import { cn } from "cn";
import { EditorSkeleton } from "./EditorSkeleton";

/**
 * Monaco на всю высоту контейнера — общий для шага «Задача» урока, дуэли и
 * страницы задачи.
 *
 * Собственный ResizeObserver вместо одного `automaticLayout`: Monaco
 * монтируется в контейнер, который в момент монтирования может быть
 * визуально скрыт (вкладка, шаг урока, свёрнутая панель) — внутренний
 * ResizeObserver Monaco после этого иногда так и остаётся на устаревшем
 * нулевом размере (проверено: `.monaco-editor` — 5px высоты даже после
 * показа и явного `editor.layout()` без аргументов), а `layout()` с
 * размерами, измеренными снаружи, чинит его надёжно.
 */
export function CodeEditor({
  value,
  onChange,
  language,
  readOnly = false,
  className,
}: {
  value: string;
  onChange?: (value: string) => void;
  // Идентификатор языка Monaco (см. entities/task/model/judge0-languages).
  language: string;
  readOnly?: boolean;
  className?: string;
}) {
  const containerRef = useRef<HTMLDivElement>(null);
  const editorRef = useRef<Parameters<OnMount>[0] | null>(null);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    const observer = new ResizeObserver(([entry]) => {
      editorRef.current?.layout({ width: entry.contentRect.width, height: entry.contentRect.height });
    });
    observer.observe(container);
    return () => observer.disconnect();
  }, []);

  // Первый вызов ResizeObserver почти всегда раньше, чем Monaco успевает
  // домонтироваться (async-загрузка воркера) — повторного колбэка не будет,
  // поэтому при монтировании редактора меряем контейнер сами.
  const handleMount: OnMount = (editor) => {
    editorRef.current = editor;
    const rect = containerRef.current?.getBoundingClientRect();
    if (rect) editor.layout({ width: rect.width, height: rect.height });
  };

  return (
    <div ref={containerRef} className={cn("min-h-0 min-w-0 overflow-hidden", className)}>
      <Editor
        height="100%"
        language={language}
        theme="vs-dark"
        value={value}
        onChange={(v) => onChange?.(v ?? "")}
        onMount={handleMount}
        loading={<EditorSkeleton />}
        options={{ fontSize: 13, minimap: { enabled: false }, automaticLayout: true, readOnly, scrollBeyondLastLine: false }}
      />
    </div>
  );
}
