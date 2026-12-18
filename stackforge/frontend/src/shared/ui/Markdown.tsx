import ReactMarkdown, { type Components } from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeHighlight from "rehype-highlight";
import { cn } from "cn";
import { CodeBlock } from "./CodeBlock";

// Текст условий, теории, описаний курсов и комментариев — Markdown (GFM:
// таблицы, списки задач, зачёркивание). Сырой HTML не рендерится вовсе
// (react-markdown по умолчанию его экранирует) — текст пишут и студенты
// (комментарии), вставить разметку или скрипт через него нельзя.
//
// Оформление — по дизайн-системе (CLAUDE.md): заголовки и «жирный» —
// JetBrains Mono (у Liter жирного начертания нет), код — тёмная панель как
// у CodePane, глубина — линией, без теней.

const components: Components = {
  h1: ({ children }) => <h2 className="mt-7 mb-3 font-mono text-[20px] font-bold tracking-tight first:mt-0">{children}</h2>,
  h2: ({ children }) => <h3 className="mt-6 mb-2.5 font-mono text-[16px] font-bold tracking-tight first:mt-0">{children}</h3>,
  h3: ({ children }) => <h4 className="mt-5 mb-2 font-mono text-[14px] font-bold first:mt-0">{children}</h4>,
  h4: ({ children }) => (
    <h5 className="mt-4 mb-1.5 font-mono text-[11px] font-bold uppercase tracking-[0.12em] text-brand first:mt-0">{children}</h5>
  ),
  p: ({ children }) => <p className="my-2.5 leading-relaxed first:mt-0 last:mb-0">{children}</p>,
  strong: ({ children }) => <strong className="font-mono font-medium text-foreground">{children}</strong>,
  em: ({ children }) => <em className="italic">{children}</em>,
  del: ({ children }) => <del className="text-muted-foreground">{children}</del>,
  a: ({ href, children }) => {
    const external = href?.startsWith("http");
    return (
      <a
        href={href}
        className="text-brand underline underline-offset-4 hover:opacity-80"
        {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
      >
        {children}
      </a>
    );
  },
  ul: ({ children, className }) => (
    <ul className={cn("my-2.5 space-y-1 pl-5", className?.includes("contains-task-list") ? "list-none pl-1" : "list-disc")}>{children}</ul>
  ),
  ol: ({ children }) => <ol className="my-2.5 list-decimal space-y-1 pl-5 marker:font-mono marker:text-muted-foreground">{children}</ol>,
  li: ({ children }) => <li className="leading-relaxed [&>ol]:my-1 [&>ul]:my-1">{children}</li>,
  blockquote: ({ children }) => (
    <blockquote className="my-3 border-l-2 border-brand bg-brand-soft/60 py-2 pr-3 pl-3.5 text-[0.95em] [&>p]:my-1">{children}</blockquote>
  ),
  hr: () => <hr className="my-6 border-t" />,
  code: ({ children, className }) => {
    // Блочный код рендерит pre (ниже) — сюда попадает только строчный.
    if (className?.includes("language-") || className?.includes("hljs")) return <code className={className}>{children}</code>;
    return <code className="rounded-sm bg-muted px-1 py-0.5 font-mono text-[0.88em]">{children}</code>;
  },
  pre: ({ children }) => {
    const child = Array.isArray(children) ? children[0] : children;
    const className =
      child && typeof child === "object" && "props" in child
        ? String((child.props as { className?: string }).className ?? "")
        : "";
    const lang = /language-([\w+#-]+)/.exec(className)?.[1] ?? "";
    return <CodeBlock lang={lang}>{children}</CodeBlock>;
  },
  table: ({ children }) => (
    <div className="my-3 overflow-x-auto rounded-md border">
      <table className="w-full border-collapse text-[0.95em]">{children}</table>
    </div>
  ),
  thead: ({ children }) => <thead className="bg-muted">{children}</thead>,
  th: ({ children }) => (
    <th className="border-b px-3 py-2 text-left font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">{children}</th>
  ),
  td: ({ children }) => <td className="border-b px-3 py-2 align-top [tr:last-child>&]:border-b-0">{children}</td>,
  input: ({ checked }) => (
    <input type="checkbox" checked={checked} readOnly disabled className="mr-2 size-3.5 translate-y-0.5 accent-[var(--brand-indigo)]" />
  ),
  img: ({ src, alt }) =>
    typeof src === "string" ? (
      // eslint-disable-next-line @next/next/no-img-element -- внешние картинки из текста автора, размеры неизвестны
      <img src={src} alt={alt ?? ""} className="my-3 max-w-full rounded-md border" />
    ) : null,
};

/** Отрисовка Markdown-текста по дизайн-системе. size — кегль основного текста. */
export function Markdown({ children, className, size = "base" }: { children: string; className?: string; size?: "sm" | "base" }) {
  return (
    <div className={cn("min-w-0 break-words text-foreground", size === "sm" ? "text-[13.5px]" : "text-[14.5px]", className)}>
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        // Подсветка только блоков с указанным языком (detect выключен — не гадаем
        // по тексту), неизвестный язык не ломает рендер.
        rehypePlugins={[[rehypeHighlight, { detect: false, ignoreMissing: true }]]}
        components={components}
      >
        {children}
      </ReactMarkdown>
    </div>
  );
}
