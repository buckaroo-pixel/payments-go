import { cn } from "cn";

// Свои компоненты — только там, где примитива в shadcn нет (см. CLAUDE.md,
// "Дизайн-система" → "Компоненты"): логотип, Eyebrow, CodePane.

/** Надзаголовок: JetBrains Mono, капс, широкий трекинг. */
export function Eyebrow({
  children,
  tone = "muted",
  className,
}: {
  children: React.ReactNode;
  tone?: "muted" | "brand" | "state";
  className?: string;
}) {
  return (
    <span
      className={cn(
        "block font-mono text-[10.5px] font-bold uppercase tracking-[0.12em]",
        tone === "muted" && "text-muted-foreground",
        tone === "brand" && "text-brand",
        tone === "state" && "text-state",
        className,
      )}
    >
      {children}
    </span>
  );
}

/**
 * Тёмная панель кода/вывода — одинаковая в обеих темах (--code, см.
 * globals.css): настоящий терминал/дифф не подчиняется теме приложения.
 */
export function CodePane({
  title,
  children,
  footer,
  className,
}: {
  title?: string;
  children: React.ReactNode;
  footer?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("flex min-h-0 min-w-0 flex-col overflow-hidden rounded-md border bg-code", className)}>
      {title ? (
        <div className="flex shrink-0 items-center gap-2 border-b border-white/10 px-3.5 py-2 font-mono text-[11px] uppercase tracking-[0.12em] text-zinc-500">
          <span className="size-1.5 shrink-0 rounded-full bg-state" />
          {title}
        </div>
      ) : null}
      <pre className="min-h-0 flex-1 overflow-auto whitespace-pre-wrap px-3.5 py-3 font-mono text-[12.5px] leading-[1.8] text-zinc-200">
        {children}
      </pre>
      {footer}
    </div>
  );
}
