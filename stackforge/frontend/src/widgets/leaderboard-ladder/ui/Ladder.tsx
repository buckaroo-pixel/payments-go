"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { ArrowDown, ArrowUp, Crown, Minus } from "lucide-react";
import { cn } from "cn";
import { UserAvatar } from "@/entities/avatar/ui/UserAvatar";
import { profileHref } from "@/entities/user/model/href";
import type { Task } from "@/entities/task/model/types";
import { ChallengeButton } from "@/features/challenge-to-duel";
import { Eyebrow } from "@/shared/ui/kit";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";

// Цвета медалей подобраны под обе темы — одни на лестницу и прошлые сезоны.
const MEDAL: Record<number, string> = {
  1: "text-[#C08A1E] dark:text-[#E3B341]",
  2: "text-[#8B93A1] dark:text-[#B8BFCB]",
  3: "text-[#A76A32] dark:text-[#CD8C4F]",
};


export interface LadderRow {
  place: number;
  userId: number;
  nickname: string;
  isMe: boolean;
  // tier — дан на вкладке дуэлей, кю на вкладке очков; undefined — нет дана
  // ещё (ниже 1 дана), тогда ступень не показываем вовсе (не подменяем кю).
  tier?: string;
  metric: string;
  extra: string;
  // movement — сдвиг места за неделю (положительное — поднялся); undefined —
  // участника не было в недельном снимке (новичок недели), рисуется прочерк.
  movement?: number;
}

// Movement — стрелка недельного движения: вверх — success,
// вниз — destructive; без движения и не было в снимке (новичок недели) —
// прочерк, пустой ячейки нет (решение владельца).
function Movement({ value }: { value?: number }) {
  if (value === undefined || value === 0) {
    return (
      <span className="flex items-center justify-end font-mono text-[11.5px] text-muted-foreground">
        <Minus className="size-3" />
      </span>
    );
  }
  const up = value > 0;
  return (
    <span className={cn("flex items-center justify-end gap-0.5 font-mono text-[11.5px]", up ? "text-success" : "text-destructive")}>
      {up ? <ArrowUp className="size-3" /> : <ArrowDown className="size-3" />}
      {Math.abs(value)}
    </span>
  );
}

/**
 * Лестница лидерборда: своя строка липнет снизу, когда ушла из видимой
 * части (IntersectionObserver, порог 0.85), или показывается всегда, если своего места вообще нет на
 * загруженной странице (см. CLAUDE.md, "Шаг 5" — "видна всегда, даже если
 * человек на 340 месте"). Медали — только когда участников трое и больше:
 * бронза при троих выглядит издевательством.
 */
export function Ladder({
  rows,
  total,
  meRow,
  metricLabel,
  extraLabel,
  notRankedCaption,
  challengeTasks,
}: {
  rows: LadderRow[];
  total: number;
  meRow: LadderRow | null;
  metricLabel: string;
  extraLabel: string;
  notRankedCaption: React.ReactNode;
  // challengeTasks — задачи окна «Вызвать» в чужих строках; пусто — колонки
  // вызова нет (нечего предложить для гонки).
  challengeTasks?: Task[];
}) {
  const canChallenge = !!challengeTasks && challengeTasks.length > 0;
  const scrollRef = useRef<HTMLDivElement>(null);
  const meRowRef = useRef<HTMLTableRowElement>(null);
  const [meVisible, setMeVisible] = useState(true);
  const meInRows = meRow ? rows.some((r) => r.userId === meRow.userId) : false;
  const showMedals = total >= 3;

  useEffect(() => {
    const root = scrollRef.current;
    const target = meRowRef.current;
    if (!root || !target || !meInRows) return;
    const io = new IntersectionObserver(([entry]) => setMeVisible(entry.isIntersecting), { root, threshold: 0.85 });
    io.observe(target);
    return () => io.disconnect();
  }, [meInRows, rows]);

  const stickyVisible = !!meRow && (!meInRows || !meVisible);

  function renderPlace(place: number, isMe: boolean) {
    return (
      <span className={cn("flex items-center gap-1.5 font-mono text-[13px]", isMe ? "font-bold text-brand" : showMedals && MEDAL[place] ? "text-foreground" : "text-muted-foreground")}>
        {place}
        {showMedals && MEDAL[place] && <Crown className={cn("size-3.5", MEDAL[place])} />}
      </span>
    );
  }

  function renderFighter(row: LadderRow) {
    return (
      <span className="flex items-center gap-2.5">
        <UserAvatar userId={row.userId} />
        <Link
          href={profileHref(row.nickname)}
          className={cn("font-mono text-[13px] hover:text-brand hover:underline", row.isMe && "font-bold text-brand")}
        >
          @{row.nickname}
        </Link>
      </span>
    );
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div ref={scrollRef} className="min-h-0 flex-1 overflow-y-auto overflow-x-auto">
        <Table>
          <TableHeader className="sticky top-0 z-10 bg-card">
            <TableRow className="hover:bg-transparent">
              <TableHead className="w-14 pl-5">
                <Eyebrow>место</Eyebrow>
              </TableHead>
              <TableHead>
                <Eyebrow>боец</Eyebrow>
              </TableHead>
              <TableHead className="hidden w-24 md:table-cell">
                <Eyebrow>ступень</Eyebrow>
              </TableHead>
              <TableHead className="w-28 text-right">
                <Eyebrow className="text-right">{metricLabel}</Eyebrow>
              </TableHead>
              <TableHead className="w-28 text-right">
                <Eyebrow className="text-right">{extraLabel}</Eyebrow>
              </TableHead>
              <TableHead className={cn("hidden w-20 text-right md:table-cell", !canChallenge && "pr-5")}>
                <Eyebrow className="text-right">неделя</Eyebrow>
              </TableHead>
              {canChallenge && <TableHead className="w-24 pr-5" />}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => (
              <TableRow key={r.userId} ref={r.isMe ? meRowRef : undefined} className={cn("border-l-2 border-transparent", r.isMe && "border-l-brand bg-brand-soft")}>
                <TableCell className="pl-5">{renderPlace(r.place, r.isMe)}</TableCell>
                <TableCell>{renderFighter(r)}</TableCell>
                <TableCell className="hidden font-mono text-[12px] text-muted-foreground md:table-cell">{r.tier ?? "—"}</TableCell>
                <TableCell className="text-right font-mono text-[14px]">{r.metric}</TableCell>
                <TableCell className="text-right font-mono text-[12px] text-muted-foreground">{r.extra}</TableCell>
                <TableCell className={cn("hidden md:table-cell", !canChallenge && "pr-5")}>
                  <Movement value={r.movement} />
                </TableCell>
                {canChallenge && (
                  <TableCell className="pr-5 text-right">
                    {!r.isMe && <ChallengeButton opponentId={r.userId} opponentNickname={r.nickname} tasks={challengeTasks} />}
                  </TableCell>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      {meRow === null && <div className="border-t px-5 py-3 text-[12.5px] text-muted-foreground">{notRankedCaption}</div>}

      {stickyVisible && meRow && (
        <div className="flex items-center border-t border-l-2 border-l-brand bg-brand-soft py-2.5 duration-150 animate-in fade-in slide-in-from-bottom-2">
          <span className="flex w-14 items-center gap-1.5 pl-5">{renderPlace(meRow.place, true)}</span>
          <span className="flex-1">{renderFighter(meRow)}</span>
          <span className="hidden w-24 font-mono text-[12px] text-muted-foreground md:block">{meRow.tier ?? "—"}</span>
          <span className="w-28 text-right font-mono text-[14px]">{meRow.metric}</span>
          <span className="w-28 text-right font-mono text-[12px] text-muted-foreground">{meRow.extra}</span>
          <span className={cn("hidden w-20 md:block", !canChallenge && "pr-5")}>
            <Movement value={meRow.movement} />
          </span>
          {canChallenge && <span className="w-24 pr-5" />}
        </div>
      )}
    </div>
  );
}
