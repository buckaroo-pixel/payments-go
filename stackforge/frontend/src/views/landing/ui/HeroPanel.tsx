"use client";

import { useState } from "react";
import { cn } from "cn";
import { Tabs, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { CodePane, Eyebrow } from "@/shared/ui/kit";

type PanelTab = "code" | "sandbox";

// Переключатель вместо статичной картинки — вместо того чтобы подписывать
// демо конкретным предметом ("это наш курс Python"), показываем сам
// механизм: один и тот же процесс проверки работает и для кода, и для
// инфраструктуры, преподаватель выбирает движок под свой курс. Оба примера —
// иллюстрация механики, не отчётность (см. CLAUDE.md, "Шаг 8").
//
// Без анимации при наведении: карточка — иллюстрация, не кнопка, подъём на
// hover обещал кликабельность, которой нет.
export function HeroPanel() {
  const [tab, setTab] = useState<PanelTab>("code");

  return (
    <div className="overflow-hidden rounded-md border border-border bg-surface">
      <Tabs value={tab} onValueChange={(v) => setTab(v as PanelTab)}>
        <div className="mx-1.5 mt-1.5">
          <TabsList>
            <TabsTrigger value="code">
              <span className="sm:hidden">Код</span>
              <span className="hidden sm:inline">Проверка кода</span>
            </TabsTrigger>
            <TabsTrigger value="sandbox">
              <span className="sm:hidden">Терминал</span>
              <span className="hidden sm:inline">Проверка в терминале</span>
            </TabsTrigger>
          </TabsList>
        </div>
        {/* Оба всегда в разметке, в одной grid-ячейке — переключение вкладки
            не меняет высоту карточки (высота по более высокому контенту). */}
        <div className="grid">
          <div className={cn("col-start-1 row-start-1 p-3", tab !== "code" && "invisible pointer-events-none")}>
            <CodePanel />
          </div>
          <div className={cn("col-start-1 row-start-1 flex p-3", tab !== "sandbox" && "invisible pointer-events-none")}>
            <TerminalPanel />
          </div>
        </div>
      </Tabs>
    </div>
  );
}

const TEST_CASES = [
  { call: "merge_intervals([[1,3],[2,6],[8,10]])", expected: "[[1,6],[8,10]]" },
  { call: "merge_intervals([[1,4],[4,5]])", expected: "[[1,5]]" },
  { call: "merge_intervals([[1,4]])", expected: "[[1,4]]" },
];

const SOLUTION = `def merge_intervals(ranges):
    ranges.sort()
    out = [ranges[0]]
    for lo, hi in ranges[1:]:
        if lo <= out[-1][1]:
            out[-1][1] = max(out[-1][1], hi)
        else:
            out.append([lo, hi])`;

const PY_KEYWORDS = new Set(["def", "for", "in", "if", "else", "elif", "return", "while", "and", "or", "not"]);
const PY_BUILTINS = new Set(["max", "min", "len", "range", "print", "sorted"]);

type TokenKind = "keyword" | "function" | "builtin" | "number" | "punctuation" | "plain";

const TOKEN_CLASS: Record<TokenKind, string | undefined> = {
  keyword: "text-syntax-keyword",
  function: "text-syntax-function",
  builtin: "text-syntax-builtin",
  number: "text-syntax-number",
  punctuation: "text-syntax-punctuation",
  plain: undefined,
};

/**
 * Разбивает фрагмент Python на токены для подсветки. Пример в hero один и
 * фиксированный, поэтому хватает словаря и регулярки — тащить на лендинг
 * подсветчик ради восьми строк незачем.
 */
function tokenizePython(source: string): { text: string; kind: TokenKind }[] {
  const tokens: { text: string; kind: TokenKind }[] = [];
  for (const match of source.matchAll(/([A-Za-z_]\w*)|(\d+)|([()[\]:,.])|(\s+|[^\w\s()[\]:,.]+)/g)) {
    const [text, word, number, punctuation] = match;
    let kind: TokenKind = "plain";
    if (word) {
      const next = source[match.index + text.length];
      const prev = source.slice(0, match.index).trimEnd();
      if (PY_KEYWORDS.has(word)) kind = "keyword";
      else if (PY_BUILTINS.has(word) && next === "(") kind = "builtin";
      else if (next === "(" || prev.endsWith("def")) kind = "function";
    } else if (number) kind = "number";
    else if (punctuation) kind = "punctuation";
    tokens.push({ text, kind });
  }
  return tokens;
}

function PythonCode({ source }: { source: string }) {
  return tokenizePython(source).map((token, i) => (
    <span key={i} className={TOKEN_CLASS[token.kind]}>
      {token.text}
    </span>
  ));
}

function CodePanel() {
  return (
    <div>
      <div className="mb-2 flex items-center gap-3">
        <Eyebrow>автопроверка · 3 тест-кейса</Eyebrow>
      </div>
      <CodePane title="solution.py">
        <PythonCode source={SOLUTION} />
      </CodePane>
      <div className="mt-2 rounded-md border">
        <ul className="flex flex-col">
          {TEST_CASES.map((testCase) => (
            <li key={testCase.call} className="flex items-center justify-between gap-3 border-t px-3 py-2 font-mono text-xs first:border-t-0">
              <span className="min-w-0 truncate text-muted-foreground">{testCase.call}</span>
              <span className="flex shrink-0 items-center gap-1.5 text-success">{testCase.expected}</span>
            </li>
          ))}
        </ul>
        <div className="border-t px-3 py-2 text-right font-mono text-xs font-medium text-success">3/3 пройдено · 0.04с</div>
      </div>
    </div>
  );
}

const TERMINAL_LINES: { prompt?: boolean; text: string; tone?: "muted" | "danger" | "success" }[] = [
  { prompt: true, text: "systemctl status nginx" },
  { text: "Active: failed (Result: exit-code)", tone: "danger" },
  { prompt: true, text: "journalctl -u nginx -n 3" },
  { text: "bind() to 0.0.0.0:80 failed — Address already in use", tone: "muted" },
  { prompt: true, text: "systemctl stop apache2 && systemctl start nginx" },
  { prompt: true, text: "systemctl status nginx" },
  { text: "Active: active (running) — задача решена", tone: "success" },
];

// Терминал тянется до низа карточки (её высоту задаёт вкладка с кодом) и
// заканчивается пустым приглашением с курсором — как живой шелл, а не
// обрезанный скриншот.
function TerminalPanel() {
  return (
    <div className="flex min-w-0 flex-1 flex-col">
      <div className="mb-2 flex items-center gap-3">
        <Eyebrow>ssh_sandbox · одноразовая машина</Eyebrow>
      </div>
      <CodePane title="student@sandbox:~" className="flex-1">
        {TERMINAL_LINES.map((line, i) => (
          <div
            key={i}
            className={cn(
              line.tone === "danger" && "text-destructive",
              line.tone === "success" && "text-success",
              line.tone === "muted" && "text-zinc-500",
            )}
          >
            {line.prompt && <span className="text-success">$ </span>}
            {line.text}
          </div>
        ))}
        <div>
          <span className="text-success">$ </span>
          <span className="inline-block h-[1.1em] w-[0.6em] translate-y-[0.2em] bg-zinc-400" aria-hidden />
        </div>
      </CodePane>
    </div>
  );
}
