"use client";

import { CheckCircle2, CircleDot, Clock3, Flag, Swords, XCircle } from "lucide-react";
import type { DuelEvent } from "@/entities/duel/model/types";

const labels: Record<DuelEvent["type"], string> = {
  challenged: "Вызов отправлен",
  accepted: "Вызов принят",
  started: "Гонка началась",
  solved: "Задача решена",
  conceded: "Участник сдался",
  timeout: "Время вышло",
  finished: "Дуэль завершена",
  declined: "Вызов отклонён",
  cancelled: "Вызов отменён",
  expired: "Вызов истёк",
};

function EventIcon({ type }: { type: DuelEvent["type"] }) {
  const className = "size-3.5";
  if (type === "challenged" || type === "started") return <Swords className={className} aria-hidden />;
  if (type === "accepted" || type === "solved") return <CheckCircle2 className={className} aria-hidden />;
  if (type === "conceded") return <Flag className={className} aria-hidden />;
  if (type === "timeout" || type === "expired") return <Clock3 className={className} aria-hidden />;
  if (type === "declined" || type === "cancelled") return <XCircle className={className} aria-hidden />;
  return <CircleDot className={className} aria-hidden />;
}

export function DuelEventHistory({
  events,
  challengerId,
  challengerName,
  opponentName,
}: {
  events: DuelEvent[];
  challengerId: number;
  challengerName: string;
  opponentName: string;
}) {
  if (events.length === 0) return null;
  return (
    <details className="mt-4 rounded-md border bg-card px-3.5 py-3">
      <summary className="cursor-pointer font-mono text-[11.5px] text-muted-foreground">Ход дуэли · {events.length}</summary>
      <ol className="mt-3 space-y-3 border-l pl-4">
        {events.map((event, index) => {
          const actor = event.actor_id == null
            ? null
            : event.actor_id === challengerId ? challengerName : opponentName;
          return (
            <li key={`${event.type}-${event.at}-${index}`} className="relative text-xs">
              <span className="absolute -left-[23px] top-0.5 flex size-4 items-center justify-center rounded-full bg-background text-muted-foreground">
                <EventIcon type={event.type} />
              </span>
              <div className="font-medium">{labels[event.type]}</div>
              <div className="mt-0.5 text-muted-foreground">
                {actor && `${actor} · `}
                {new Date(event.at).toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit", second: "2-digit" })}
              </div>
            </li>
          );
        })}
      </ol>
    </details>
  );
}
