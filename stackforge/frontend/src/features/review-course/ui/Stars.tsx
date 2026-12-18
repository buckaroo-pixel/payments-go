import { Star } from "lucide-react";
import { cn } from "cn";

// Stars — оценка звёздами (только показ). Целая часть закрашена, остальное — контур.
export function Stars({ value, className }: { value: number; className?: string }) {
  const full = Math.round(value);
  return (
    <span role="img" aria-label={`Оценка ${value} из 5`} className={cn("inline-flex gap-0.5 text-state", className)}>
      {[1, 2, 3, 4, 5].map((n) => (
        <Star key={n} className={cn("size-3.5", n <= full ? "fill-current" : "text-muted-foreground/50")} aria-hidden />
      ))}
    </span>
  );
}
