import type { Rank } from "../model/types";

// Ранг показывается ступенью ("9 кю", "1 дан"), а не романизированным виртю
// (Makoto I, Gi I — само по себе ничего не значит читателю, см. ревью волны 2).
export function RankBadge({ rank }: { rank: Rank }) {
  return (
    <span
      className="inline-flex items-center rounded bg-brand px-2.5 py-1 font-mono text-xs text-white dark:text-background"
      title={`${rank.points} очков`}
    >
      {rank.kyu} кю
    </span>
  );
}
