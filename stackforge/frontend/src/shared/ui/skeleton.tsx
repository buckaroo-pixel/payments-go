import { cn } from "cn"

// bg-muted, не bg-primary/10 — ember зарезервирован под CTA, скелетоны
// возникают на каждой навигации, заливать их акцентом нельзя (см.
// CLAUDE.md, "Дизайн-система").
function Skeleton({ className, ...props }: React.ComponentProps<"div">) {
  return <div data-slot="skeleton" className={cn("animate-pulse rounded-md bg-muted", className)} {...props} />
}

export { Skeleton }
