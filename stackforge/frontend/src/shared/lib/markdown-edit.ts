// Чистые операции редактора Markdown над текстом и выделением [start, end):
// возвращают новое значение и новое выделение. DOM не трогают — поэтому
// проверяются отдельно от компонента (shared/ui/MarkdownEditor).
export interface EditResult {
  value: string;
  start: number;
  end: number;
}

// Префикс строки, который не входит в выделяемый текст: отступ и маркер
// списка, цитаты или заголовка («  - », «> », «## »). Обёртка ставится после него.
const LINE_PREFIX = /^(\s*(?:(?:[-*+] |\d+\. |> |#{1,6} )\s*)*)/;

/**
 * Обернуть выделение в before/after; повторный вызов на уже обёрнутом тексте
 * снимает обёртку. Пробелы по краям выделения в обёртку не попадают («** текст**»
 * не работает в Markdown). У многострочного выделения каждая непустая строка
 * оборачивается отдельно, с сохранением маркеров списка и пустых строк между
 * абзацами: выделение вида «**…\n\n…**» через границу абзаца не работает.
 */
export function wrapSelection(value: string, start: number, end: number, before: string, after = before, placeholder = "текст"): EditResult {
  const raw = value.slice(start, end);
  if (raw.includes("\n")) return wrapLines(value, start, end, before, after);

  // Пробелы по краям — наружу.
  const lead = raw.length - raw.trimStart().length;
  const trail = raw.length - raw.trimEnd().length;
  if (raw.trim() !== "") {
    start += lead;
    end -= trail;
  }
  const selected = value.slice(start, end);
  const outerBefore = value.slice(Math.max(0, start - before.length), start);
  const outerAfter = value.slice(end, end + after.length);
  if (selected && outerBefore === before && outerAfter === after) {
    return {
      value: value.slice(0, start - before.length) + selected + value.slice(end + after.length),
      start: start - before.length,
      end: end - before.length,
    };
  }
  const inner = selected || placeholder;
  const next = value.slice(0, start) + before + inner + after + value.slice(end);
  return { value: next, start: start + before.length, end: start + before.length + inner.length };
}

/** Обёртка многострочного выделения построчно (см. wrapSelection). */
function wrapLines(value: string, start: number, end: number, before: string, after: string): EditResult {
  const [from, to] = lineRange(value, start, end);
  // Берём строки целиком: выделение, начатое посреди строки, всё равно
  // даёт валидную разметку по строкам.
  const lines = value.slice(from, to).split("\n");
  const parts = lines.map((line) => {
    const prefix = LINE_PREFIX.exec(line)?.[1] ?? "";
    const body = line.slice(prefix.length).trimEnd();
    return { prefix, body, rest: line.slice(prefix.length + body.length) };
  });
  const filled = parts.filter((p) => p.body !== "");
  const isWrapped = (body: string) =>
    body.length > before.length + after.length &&
    body.startsWith(before) &&
    body.endsWith(after) &&
    // «*» не принимаем за обёртку «**» (жирный не снимается как курсив).
    !(before === "*" && body.startsWith("**") && body.endsWith("**") && !(body.startsWith("***") && body.endsWith("***")));
  const unwrap = filled.length > 0 && filled.every((p) => isWrapped(p.body));
  const block = parts
    .map((p) => {
      if (p.body === "") return p.prefix + p.rest;
      const body = unwrap ? p.body.slice(before.length, p.body.length - after.length) : before + p.body + after;
      return p.prefix + body + p.rest;
    })
    .join("\n");
  return { value: value.slice(0, from) + block + value.slice(to), start: from, end: from + block.length };
}

/** Границы строк, затронутых выделением. */
function lineRange(value: string, start: number, end: number): [number, number] {
  const from = value.lastIndexOf("\n", start - 1) + 1;
  const nl = value.indexOf("\n", end);
  return [from, nl === -1 ? value.length : nl];
}

/** Префикс к каждой затронутой строке («- », «> », «## »); если он уже у всех — снимается. */
export function toggleLinePrefix(value: string, start: number, end: number, prefix: string): EditResult {
  const [from, to] = lineRange(value, start, end);
  const lines = value.slice(from, to).split("\n");
  const all = lines.every((l) => l.startsWith(prefix));
  const next = lines.map((l) => (all ? l.slice(prefix.length) : prefix + l.replace(/^(#{1,6} |> |- |\d+\. )/, "")));
  const block = next.join("\n");
  return { value: value.slice(0, from) + block + value.slice(to), start: from, end: from + block.length };
}

/** Нумерованный список по затронутым строкам; если уже нумерованный — снимается. */
export function toggleNumbered(value: string, start: number, end: number): EditResult {
  const [from, to] = lineRange(value, start, end);
  const lines = value.slice(from, to).split("\n");
  const all = lines.every((l) => /^\d+\. /.test(l));
  const next = lines.map((l, i) => (all ? l.replace(/^\d+\. /, "") : `${i + 1}. ${l.replace(/^(#{1,6} |> |- |\d+\. )/, "")}`));
  const block = next.join("\n");
  return { value: value.slice(0, from) + block + value.slice(to), start: from, end: from + block.length };
}

/** Блок кода из ``` вокруг выделения (на отдельных строках). */
export function codeBlock(value: string, start: number, end: number): EditResult {
  const selected = value.slice(start, end) || "код";
  const lead = start > 0 && value[start - 1] !== "\n" ? "\n" : "";
  const trail = end < value.length && value[end] !== "\n" ? "\n" : "";
  const open = `${lead}\`\`\`\n`;
  const text = open + selected + "\n```" + trail;
  return {
    value: value.slice(0, start) + text + value.slice(end),
    start: start + open.length,
    end: start + open.length + selected.length,
  };
}

/** Ссылка [текст](url): выделение становится текстом, в url ставится выделение. */
export function link(value: string, start: number, end: number): EditResult {
  const selected = value.slice(start, end) || "текст ссылки";
  const url = "https://";
  const text = `[${selected}](${url})`;
  const urlStart = start + selected.length + 3;
  return { value: value.slice(0, start) + text + value.slice(end), start: urlStart, end: urlStart + url.length };
}

/**
 * Enter в списке: продолжает маркер («- », «1. ») на новой строке; на пустом
 * пункте — убирает маркер (выход из списка). null — Enter обрабатывает браузер.
 */
export function continueList(value: string, caret: number): EditResult | null {
  const lineStart = value.lastIndexOf("\n", caret - 1) + 1;
  const line = value.slice(lineStart, caret);
  const m = /^(\s*)([-*] |(\d+)\. )(.*)$/.exec(line);
  if (!m) return null;
  const [, indent, marker, num, rest] = m;
  if (rest.trim() === "") {
    // пустой пункт — снять маркер
    return { value: value.slice(0, lineStart) + value.slice(caret), start: lineStart, end: lineStart };
  }
  const nextMarker = num ? `${Number(num) + 1}. ` : marker;
  const insert = `\n${indent}${nextMarker}`;
  const pos = caret + insert.length;
  return { value: value.slice(0, caret) + insert + value.slice(caret), start: pos, end: pos };
}
