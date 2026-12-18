import { cn } from "cn";

// Обложка — иллюстрация ветки: мини-окно редактора или терминала на тёмной
// панели (--code, одинаковая в обеих темах). Строки декоративные, не данные.
export function CourseCover({ sandbox, className }: { sandbox: boolean; className?: string }) {
  const lines = sandbox
    ? [
        ["$ ", "systemctl status nginx"],
        ["● ", "nginx.service — failed"],
        ["$ ", "journalctl -u nginx -n 5"],
      ]
    : [
        ["def ", "solve(nums):"],
        ["    ", "return sorted(nums)"],
        [">>> ", "all tests passed"],
      ];
  return (
    <div className={cn("relative overflow-hidden border-b", sandbox ? "bg-state-soft" : "bg-brand-soft", className)}>
      <div className="absolute inset-0 opacity-40 [background-image:linear-gradient(to_right,currentColor_1px,transparent_1px),linear-gradient(to_bottom,currentColor_1px,transparent_1px)] [background-size:24px_24px] text-border" aria-hidden />
      <div className="absolute inset-x-5 bottom-0 top-6 overflow-hidden rounded-t-md border border-b-0 bg-code" aria-hidden>
        <div className="flex items-center gap-1.5 border-b border-white/10 px-3 py-1.5">
          <span className="size-1.5 rounded-full bg-zinc-600" />
          <span className="size-1.5 rounded-full bg-zinc-600" />
          <span className={cn("size-1.5 rounded-full", sandbox ? "bg-state" : "bg-brand")} />
        </div>
        <div className="px-3 py-2 font-mono text-[11.5px] leading-[1.7] text-zinc-300">
          {lines.map(([k, v], i) => (
            <div key={i} className="whitespace-pre">
              <span className={sandbox ? "text-state" : "text-brand"}>{k}</span>
              {v}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
