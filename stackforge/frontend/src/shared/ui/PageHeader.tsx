import { cn } from "cn";

// Единая типографика заголовка страницы: используется на верхнем уровне
// каждого views/*/ui/*View.tsx, чтобы h1 везде выглядел одинаково. Заголовок
// экрана живёт в шапке приложения (Topbar, routeMeta) — тело его не
// повторяет: без title рисуется только описание и действия (ревью волны 2,
// п. 9). title остаётся у страниц-сущностей (название курса, задачи, потока).
export function PageHeader({
  title,
  description,
  actions,
  className,
}: {
  title?: React.ReactNode;
  description?: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("mb-4 flex flex-wrap items-start justify-between gap-4", className)}>
      <div className="flex flex-col gap-1">
        {title && <h1 className="text-2xl font-semibold tracking-tight text-foreground">{title}</h1>}
        {description && <p className="text-sm text-muted-foreground">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-3">{actions}</div>}
    </div>
  );
}
