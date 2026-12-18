"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Hourglass, Swords, WifiOff } from "lucide-react";
import type { DuelRoom } from "@/entities/duel/model/types";
import { duelModeLabel, duelStatusLabel } from "@/entities/duel/model/types";
import type { Task } from "@/entities/task/model/types";
import { taskTypeLabel } from "@/entities/task/model/types";
import { UserAvatar } from "@/entities/avatar/ui/UserAvatar";
import { profileHref } from "@/entities/user/model/href";
import { DuelResponseButtons } from "@/features/respond-to-duel";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { DuelEventHistory } from "./DuelEventHistory";
import { useDuelPresence } from "./useDuelPresence";

const POLL_MS = 2000;

function countdown(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  return `${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`;
}

function Player({ id, nickname, name, label, online }: { id: number; nickname: string; name: string; label: string; online: boolean }) {
  return (
    <div className="flex min-w-0 flex-1 flex-col items-center gap-2 text-center">
      <UserAvatar userId={id} size={64} />
      <div className="min-w-0">
        <Eyebrow className="mb-1">{label}</Eyebrow>
        {nickname ? (
          <Link href={profileHref(nickname)} className="block truncate font-mono text-[14px] hover:text-brand hover:underline">
            @{nickname}
          </Link>
        ) : (
          <span className="block truncate font-mono text-[14px]">{name}</span>
        )}
        <span className="mt-1 flex items-center justify-center gap-1.5 text-[11px] text-muted-foreground">
          <span className={`size-1.5 rounded-full ${online ? "bg-success" : "bg-muted-foreground/50"}`} />
          {online ? "в комнате" : "не в сети"}
        </span>
      </div>
    </div>
  );
}

// Лобби держит обоих участников на одном экране до ответа. После принятия
// сервер назначает общий started_at, а следующий poll заменяет лобби на
// комнату с синхронным обратным отсчётом.
export function DuelLobby({ initialDuel, currentUserId, task }: { initialDuel: DuelRoom; currentUserId: number; task: Pick<Task, "id" | "title" | "type"> }) {
  const router = useRouter();
  const [duel, setDuel] = useState(initialDuel);
  const [now, setNow] = useState(() => Date.now());
  const [clockOffset, setClockOffset] = useState(() => new Date(initialDuel.server_time).getTime() - Date.now());
  const { connected, setConnected } = useDuelPresence(duel.id, duel.status === "pending" || duel.status === "active", duel.status === "active");

  const refresh = useCallback(async () => {
    try {
      const response = await fetch(`/api/duels/${duel.id}`);
      if (!response.ok) {
        setConnected(false);
        return;
      }
      const data = await response.json() as DuelRoom | { error: string };
      if ("error" in data) {
        setConnected(false);
        return;
      }
      setConnected(true);
      if (data.status === "active") {
        router.refresh();
        return;
      }
      setClockOffset(new Date(data.server_time).getTime() - Date.now());
      setDuel(data);
    } catch {
      setConnected(false);
    }
  }, [duel.id, router, setConnected]);

  useEffect(() => {
    if (duel.status !== "pending") return;
    const poll = setInterval(refresh, POLL_MS);
    return () => clearInterval(poll);
  }, [duel.status, refresh]);

  useEffect(() => {
    if (duel.status !== "pending" && duel.status !== "active") return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [duel.status]);

  useEffect(() => {
    if (duel.status !== "active" || !duel.started_at) return;
    const delay = Math.max(0, new Date(duel.started_at).getTime() - (Date.now() + clockOffset));
    const timer = setTimeout(() => router.refresh(), delay + 100);
    return () => clearTimeout(timer);
  }, [clockOffset, duel.started_at, duel.status, router]);

  const isChallenger = currentUserId === duel.challenger_id;
  const remaining = duel.invite_expires_at ? new Date(duel.invite_expires_at).getTime() - (now + clockOffset) : 0;
  const startsIn = duel.started_at ? new Date(duel.started_at).getTime() - (now + clockOffset) : 0;

  return (
    <div className="flex min-h-0 flex-1 flex-col items-center justify-center p-5 sm:p-8">
      {!connected && (
        <div className="mb-3 flex w-full max-w-2xl items-center justify-center gap-2 rounded-md border border-state/30 bg-state-soft px-3 py-2 text-xs text-state">
          <WifiOff className="size-4" /> Связь прервана — восстанавливаем комнату автоматически
        </div>
      )}
      <Card className="w-full max-w-2xl overflow-hidden">
        <CardContent className="p-6 sm:p-8">
          <div className="mb-7 flex items-center justify-between gap-3">
            <div>
              <Eyebrow tone="state">лобби дуэли</Eyebrow>
              <h1 className="mt-1 font-mono text-xl font-bold">{task.title}</h1>
            </div>
            <Badge variant="outline" className="font-mono text-[11px] font-normal">{duelModeLabel[duel.mode]}</Badge>
          </div>

          <div className="flex items-center gap-3 sm:gap-7">
            <Player id={duel.challenger_id} nickname={duel.challenger_nickname} name={duel.challenger_name} label="вызывает" online={currentUserId === duel.challenger_id || duel.challenger_presence.online} />
            <div className="flex shrink-0 flex-col items-center gap-2">
              <Swords className="size-6 text-state" aria-hidden />
              <span className="font-mono text-xs text-muted-foreground">VS</span>
            </div>
            <Player id={duel.opponent_id} nickname={duel.opponent_nickname} name={duel.opponent_name} label="соперник" online={currentUserId === duel.opponent_id || duel.opponent_presence.online} />
          </div>

          <div className="mt-7 rounded-lg border bg-muted/40 p-4 text-center">
            {duel.status === "pending" ? (
              <>
                <div className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
                  <Hourglass className="size-4" aria-hidden />
                  {isChallenger ? "Ждём ответ соперника" : "Вас приглашают в гонку"}
                </div>
                <div className="mt-2 font-mono text-2xl">{countdown(remaining)}</div>
                <p className="mt-1 text-xs text-muted-foreground">после принятия у обоих будет 5 секунд до общего старта</p>
              </>
            ) : duel.status === "active" ? (
              <>
                <p className="font-mono text-sm text-state">Вызов принят</p>
                <div className="mt-2 font-mono text-5xl font-bold text-state tabular-nums">{Math.max(1, Math.ceil(startsIn / 1000))}</div>
                <p className="mt-2 text-sm text-muted-foreground">Условие откроется одновременно у обоих участников.</p>
              </>
            ) : (
              <>
                <p className="font-mono text-base">{duelStatusLabel[duel.status]}</p>
                <p className="mt-1 text-sm text-muted-foreground">Гонка не началась, рейтинг не изменился.</p>
              </>
            )}
          </div>

          <div className="mt-6 flex flex-col items-center gap-3">
            {duel.status === "pending" ? (
              <DuelResponseButtons
                duelId={duel.id}
                canRespond={!isChallenger}
                canCancel={isChallenger}
                size="default"
              />
            ) : duel.status === "active" ? (
              <span className="text-sm text-muted-foreground">Приготовьтесь к старту</span>
            ) : (
              <Button variant="outline" asChild><Link href="/duels">К моим дуэлям</Link></Button>
            )}
            <span className="font-mono text-[11px] text-muted-foreground">{taskTypeLabel[task.type]} · вызов истекает через 10 минут</span>
          </div>
          <DuelEventHistory
            events={duel.events}
            challengerId={duel.challenger_id}
            challengerName={duel.challenger_name}
            opponentName={duel.opponent_name}
          />
        </CardContent>
      </Card>
    </div>
  );
}
