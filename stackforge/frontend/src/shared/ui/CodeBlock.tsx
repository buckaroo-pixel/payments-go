"use client";

import { useRef, useState, type ReactNode } from "react";
import { Check, Copy } from "lucide-react";
import { copyText } from "@/shared/lib";
import { Tooltip, TooltipContent, TooltipTrigger } from "./tooltip";

// Блок кода в Markdown: тёмная панель, подпись языка и кнопка «Копировать».
// Текст берётся из DOM (textContent), а не из children: после подсветки
// синтаксиса внутри вложенные span'ы токенов.
export function CodeBlock({ lang, children }: { lang: string; children: ReactNode }) {
  const preRef = useRef<HTMLPreElement>(null);
  const [copied, setCopied] = useState(false);

  async function handleCopy() {
    const ok = await copyText(preRef.current?.textContent ?? "");
    if (!ok) return;
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  }

  return (
    <div className="my-3 overflow-hidden rounded-md border bg-code">
      <div className="flex items-center gap-2 border-b border-white/10 px-3.5 py-1.5 font-mono text-[11px] uppercase tracking-[0.12em] text-zinc-500">
        {lang && <span className="size-1.5 shrink-0 rounded-full bg-state" />}
        <span className="flex-1">{lang}</span>
        <Tooltip>
          <TooltipTrigger asChild>
            <button
              type="button"
              onClick={handleCopy}
              aria-label={copied ? "Скопировано" : "Копировать код"}
              className="inline-flex size-6 items-center justify-center rounded-md text-zinc-400 transition-colors hover:bg-white/10 hover:text-zinc-100"
            >
              {copied ? <Check className="size-3.5" /> : <Copy className="size-3.5" />}
            </button>
          </TooltipTrigger>
          <TooltipContent>{copied ? "Скопировано" : "Копировать код"}</TooltipContent>
        </Tooltip>
      </div>
      <pre ref={preRef} className="overflow-x-auto px-3.5 py-3 font-mono text-[12.5px] leading-[1.8] text-zinc-200 [&_code]:rounded-none [&_code]:bg-transparent [&_code]:p-0 [&_code]:text-[length:inherit]">
        {children}
      </pre>
    </div>
  );
}
