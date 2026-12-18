"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import Link from "next/link";
import { Trophy, Minus, TimerReset, WifiOff } from "lucide-react";
import { cn } from "cn";
// Импорт из конкретных файлов, а не из барреля entities/duel|task: те
// реэкспортируют "use server-only" api-модуль (см. features/manage-task/ui/TaskForm.tsx
// за тем же приёмом).
import {
  duelModeLabel,
  duelStatusLabel,
  type DuelRoom,
  type DuelDan,
  type DuelStatus,
  type DuelProgress,
} from "@/entities/duel/model/types";
import { taskTypeLabel, type Task, type TestCase } from "@/entities/task/model/types";
import { TaskExamples } from "@/entities/task/ui/TaskExamples";
import { Markdown } from "@/shared/ui/Markdown";
import { judge0LanguageToMonaco, type Language } from "@/entities/task/model/judge0-languages";
import type { Submission } from "@/entities/submission";
import { CodeJudgeWork, SshSandboxWork } from "@/widgets/task-work";
import { UserAvatar } from "@/entities/avatar/ui/UserAvatar";
import { profileHref } from "@/entities/user/model/href";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Eyebrow } from "@/shared/ui/kit";
import { Progress } from "@/shared/ui/progress";
import { RematchButton } from "./RematchButton";
import { ConcedeButton } from "./ConcedeButton";
import { DuelEventHistory } from "./DuelEventHistory";
import { useDuelPresence } from "./useDuelPresence";
import { DuelResponseButtons } from "@/features/respond-to-duel";

const POLL_MS = 4000;


function formatCountdown(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  const m = Math.floor(total / 60);
  const s = total % 60;
  return `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
}

function duelStatusWord(status: DuelStatus): string {
  if (status === "finished") return "матч завершён";
  if (status === "expired") return "время вышло";
  return duelStatusLabel[status];
}

function Duelist({
  userId,
  nick,
  nickname,
  dan,
  elo,
  tone,
  mirrored,
  isMe,
  progress,
  online,
}: {
  userId: number;
  nick: string;
  nickname: string;
  dan?: DuelDan;
  elo: number;
  tone: "brand" | "state";
  mirrored?: boolean;
  isMe: boolean;
  // progress — только пока гонка активна (см. DuelRace); ничего не рисуем,
  // пока по этой дуэли от участника ещё нет ни одной сдачи (undefined) — это
  // не "0%", это "ещё не начинал" (см. CLAUDE.md, "Заглушек нет").
  progress?: DuelProgress;
  online: boolean;
}) {
  return (
    <div className={cn("flex min-w-0 flex-1 items-center gap-3", mirrored && "flex-row-reverse")}>
      <UserAvatar userId={userId} size={64} />
      <div className={cn("flex min-w-0 flex-1 flex-col gap-1", mirrored && "items-end")}>
        <span className="truncate font-mono text-[14.5px]">
          {nickname ? (
            <Link href={profileHref(nickname)} className="hover:text-brand hover:underline">
              @{nickname}
            </Link>
          ) : (
            nick
          )}
          {isMe && <span className="text-muted-foreground"> (вы)</span>}
        </span>
        <span className="font-mono text-[11.5px] text-muted-foreground">
          {dan ? `${dan.dan} дан` : "без дана"} · Эло {elo}
        </span>
        <span className="flex items-center gap-1.5 text-[10.5px] text-muted-foreground">
          <span className={cn("size-1.5 rounded-full", online ? "bg-success" : "bg-muted-foreground/50")} />
          {online ? "в комнате" : "соединение потеряно"}
        </span>
        {progress && (
          <div className="flex w-full max-w-[160px] items-center gap-2">
            {/* value меняется только раз в POLL_MS (4с) — встроенный
                transition примитива (500мс) заведомо короче интервала
                опроса, полоса не пульсирует (см. CLAUDE.md, "Волна 2, Блок 1"). */}
            <Progress value={(progress.passed / progress.total) * 100} className={cn("h-1.5", tone === "state" && "[&>div]:bg-state")} />
            <span className="shrink-0 font-mono text-[10.5px] text-muted-foreground">
              {progress.passed}/{progress.total}
            </span>
          </div>
        )}
      </div>
    </div>
  );
}

function ConditionBody({
  task,
  example,
  eloStake,
}: {
  task: Task;
  example: TestCase | null;
  // eloStake — предсказанная дельта ДЛЯ ТЕКУЩЕГО пользователя, уже
  // разложенная по исходам (см. DuelRace) — сам ConditionBody про
  // challenger/opponent не знает.
  eloStake?: { win: number; lose: number };
}) {
  const tier = task.kyu_tier != null ? `${task.kyu_tier} кю` : task.dan_tier != null ? `${task.dan_tier} дан` : null;
  return (
    <>
      <div className="flex items-center gap-2.5">
        {tier && (
          <Badge
            variant="outline"
            className={cn("font-mono text-[11px] font-normal", task.dan_tier != null && "border-brand text-brand")}
          >
            {tier}
          </Badge>
        )}
        <span className="font-mono text-[11.5px] text-muted-foreground">
          {taskTypeLabel[task.type]}
          {task.language_id != null && ` · ${judge0LanguageToMonaco(task.language_id)}`}
        </span>
      </div>
      <h2 className="mt-3 font-mono text-[25px] font-bold tracking-tight">{task.title}</h2>
      <Markdown size="sm" className="mt-3">{task.description}</Markdown>

      {example && <TaskExamples testCases={[example]} />}

      {(task.cpu_time_limit != null || task.sandbox_ttl_minutes != null) && (
        <div className="mt-4 overflow-hidden rounded-md border bg-card">
          {task.cpu_time_limit != null && (
            <div className="px-3.5 py-3">
              <Eyebrow className="mb-1.5">лимит времени</Eyebrow>
              <div className="font-mono text-[15px]">{task.cpu_time_limit} с</div>
            </div>
          )}
          {task.sandbox_ttl_minutes != null && (
            <div className="px-3.5 py-3">
              <Eyebrow className="mb-1.5">песочница живёт</Eyebrow>
              <div className="font-mono text-[15px]">{task.sandbox_ttl_minutes} мин</div>
            </div>
          )}
        </div>
      )}

      {eloStake && (
        <div className="mt-4 overflow-hidden rounded-md border bg-card">
          <div className="px-3.5 py-3">
            <Eyebrow className="mb-1.5">ставка Эло</Eyebrow>
            <div className="flex items-center gap-4 font-mono text-[15px]">
              <span className="text-success">+{eloStake.win}</span>
              <span className="text-destructive">−{eloStake.lose}</span>
            </div>
          </div>
        </div>
      )}
    </>
  );
}

// Условие показано дважды — целиком на lg+ (без вкладок, рядом с работой:
// разделять код и условие во время боя нельзя, см. CLAUDE.md, "Шаг 7"), и
// раскрывающимся блоком на узких — тот же приём, что у LessonToc/LessonTocSheet.
function ConditionPanel({
  task,
  example,
  eloStake,
  history,
}: {
  task: Task;
  example: TestCase | null;
  eloStake?: { win: number; lose: number };
  history?: ReactNode;
}) {
  return (
    <>
      <section className="hidden w-[460px] shrink-0 overflow-y-auto border-r px-6 pb-6 pt-5 lg:block">
        <ConditionBody task={task} example={example} eloStake={eloStake} />
        {history}
      </section>
      <details className="shrink-0 border-b bg-card px-5 py-3 lg:hidden">
        <summary className="cursor-pointer font-mono text-[12.5px] text-muted-foreground">Условие — {task.title}</summary>
        <div className="mt-3 rounded-md border p-4">
          <ConditionBody task={task} example={example} eloStake={eloStake} />
          {history}
        </div>
      </details>
    </>
  );
}

// DuelOutcome — три разных исхода, не два: победа/поражение/ничья.
// Ничья возможна двумя разными путями (счёт равный ИЛИ никто не сдал) —
// домен их не различает (оба — winner_id=null, см. backend), различие
// строго на фронте по уже присланным счётчикам прогресса, без нового
// эндпоинта (см. CLAUDE.md, "Волна 2, Блок 1").
function DuelOutcome({
  duel,
  currentUserId,
  duelId,
}: {
  duel: DuelRoom;
  currentUserId: number;
  duelId: number;
}) {
  const isChallenger = duel.challenger_id === currentUserId;
  const won = duel.winner_id === currentUserId;
  const lost = duel.winner_id !== undefined && duel.winner_id !== currentUserId;
  const isDraw = duel.winner_id === undefined;

  const myRating = isChallenger ? duel.challenger_rating : duel.opponent_rating;
  const myRatingBefore = isChallenger ? duel.challenger_rating_before : duel.opponent_rating_before;
  const myRatingAfter = isChallenger ? duel.challenger_rating_after : duel.opponent_rating_after;
  // Снимок пишется только у решённой (не ничейной) ranked-дуэли (см.
  // backend, ResolveActiveDuel) — у ничьей его нет ни разу, поэтому ветка
  // "как есть, без ±0" для ничьей срабатывает сама, без отдельной проверки
  // isDraw здесь.
  const hasSnapshot = myRatingBefore != null && myRatingAfter != null;
  const delta = hasSnapshot ? myRatingAfter! - myRatingBefore! : 0;

  const myProgress = isChallenger ? duel.challenger_progress : duel.opponent_progress;
  const opponentProgress = isChallenger ? duel.opponent_progress : duel.challenger_progress;
  const nobodySubmitted = !myProgress && !opponentProgress;

  const title = won ? "Победа" : lost ? "Поражение" : "Ничья";
  const caption = isDraw ? (nobodySubmitted ? "время вышло, никто не сдал" : "время вышло, счёт равный") : null;

  return (
    <div className="flex flex-1 flex-col items-center justify-center gap-5 p-8 text-center">
      {won ? (
        <Trophy className="size-10 text-success" />
      ) : lost ? (
        <Trophy className="size-10 text-muted-foreground" />
      ) : (
        <Minus className="size-10 text-foreground" />
      )}
      <div>
        <div className="font-mono text-[28px] font-bold tracking-tight">{title}</div>
        {caption && <p className="mt-1 font-mono text-[13px] text-muted-foreground">{caption}</p>}
        {duel.mode === "ranked" &&
          (hasSnapshot ? (
            <div className="mt-3">
              <div
                className={cn(
                  "font-mono text-[22px] font-bold",
                  delta > 0 ? "text-success" : delta < 0 ? "text-destructive" : "text-muted-foreground",
                )}
              >
                {delta > 0 ? "+" : ""}
                {delta}
              </div>
              <p className="mt-1 font-mono text-[13px] text-muted-foreground">
                {myRatingBefore} → {myRatingAfter}
              </p>
            </div>
          ) : (
            // Ничья — рейтинг как есть, без ±0: ноль со знаком выглядит как
            // ошибка расчёта, не как "ничего не изменилось" (см. CLAUDE.md,
            // "Волна 2, Блок 1").
            <p className="mt-2 font-mono text-[13px] text-muted-foreground">рейтинг: {myRating}</p>
          ))}
      </div>
      <div className="w-full max-w-md text-left">
        <DuelEventHistory
          events={duel.events}
          challengerId={duel.challenger_id}
          challengerName={duel.challenger_name}
          opponentName={duel.opponent_name}
        />
      </div>
      <div className="flex items-center gap-3">
        <Button variant="outline" className="h-11" asChild>
          <Link href="/leaderboard">В лидерборд</Link>
        </Button>
        {duel.rematch ? (
          duel.rematch.status === "pending" && currentUserId === duel.rematch.opponent_id ? (
            <DuelResponseButtons duelId={duel.rematch.id} canRespond canCancel={false} size="default" />
          ) : (
            <Button className="h-11" asChild>
              <Link href={`/duels/${duel.rematch.id}`}>
                {duel.rematch.status === "pending" ? "Реванш предложен" : "Открыть реванш"}
              </Link>
            </Button>
          )
        ) : (
          <RematchButton duelId={duelId} />
        )}
      </div>
    </div>
  );
}

export function DuelRace({
  duelId,
  initialDuel,
  task,
  initialSubmission,
  currentUserId,
  example,
  languages,
}: {
  duelId: number;
  initialDuel: DuelRoom;
  task: Task;
  initialSubmission: Submission | null;
  currentUserId: number;
  example: TestCase | null;
  languages: Language[];
}) {
  const [duel, setDuel] = useState(initialDuel);
  const [now, setNow] = useState(() => Date.now());
  const [clockOffset, setClockOffset] = useState(() => new Date(initialDuel.server_time).getTime() - Date.now());
  const activePresence = duel.status === "active";
  const { connected, setConnected } = useDuelPresence(duelId, activePresence, activePresence);

  const refreshDuel = useCallback(async () => {
    try {
      const response = await fetch(`/api/duels/${duelId}`);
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
      setClockOffset(new Date(data.server_time).getTime() - Date.now());
      setDuel(data);
    } catch {
      setConnected(false);
    }
  }, [duelId, setConnected]);

  // Поллинг — счёт соперника (доля пройденных тестов) и исход, если решил
  // соперник или истекло время (см. backend, ленивое разрешение на чтении).
  useEffect(() => {
    if (duel.status !== "active" && duel.status !== "finished" && duel.status !== "expired") return;
    if (duel.status !== "active" && duel.rematch && duel.rematch.status !== "pending") return;
    const interval = setInterval(refreshDuel, POLL_MS);
    return () => clearInterval(interval);
  }, [duel.rematch, duel.status, refreshDuel]);

  useEffect(() => {
    if (duel.status !== "active" || !duel.started_at) return;
    const tick = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(tick);
  }, [duel.status, duel.started_at]);

  const isChallenger = currentUserId === duel.challenger_id;
  const isCodeJudge = task.language_id !== undefined;
  const isActive = duel.status === "active";
  const serverNow = now + clockOffset;
  const startsInMs = duel.started_at ? new Date(duel.started_at).getTime() - serverNow : null;
  const raceStarted = isActive && startsInMs !== null && startsInMs <= 0;
  const remainingMs = duel.expires_at ? new Date(duel.expires_at).getTime() - serverNow : null;
  const tierLabel = task.kyu_tier != null ? `${task.kyu_tier} кю` : task.dan_tier != null ? `${task.dan_tier} дан` : null;
  // Ставка разложена по исходам ДЛЯ ТЕКУЩЕГО пользователя — сама eloStake от
  // backend приходит в терминах challenger/opponent (см. entities/duel).
  const eloStake = duel.elo_stake
    ? {
        win: isChallenger ? duel.elo_stake.challenger_if_win : duel.elo_stake.opponent_if_win,
        lose: isChallenger ? duel.elo_stake.opponent_if_win : duel.elo_stake.challenger_if_win,
      }
    : undefined;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {!connected && (
        <div className="flex shrink-0 items-center justify-center gap-2 border-b border-state/30 bg-state-soft px-3 py-2 text-xs text-state">
          <WifiOff className="size-4" /> Связь прервана — прогресс сохранён, переподключаемся автоматически
        </div>
      )}
      <div className="flex shrink-0 flex-col items-center gap-4 border-b bg-card px-5 py-4 md:h-[116px] md:flex-row md:gap-6 md:px-8 md:py-0">
        <Duelist
          userId={duel.challenger_id}
          nick={duel.challenger_name}
          nickname={duel.challenger_nickname}
          dan={duel.challenger_dan}
          elo={duel.challenger_rating}
          tone="brand"
          isMe={duel.challenger_id === currentUserId}
          progress={raceStarted ? duel.challenger_progress : undefined}
          online={currentUserId === duel.challenger_id || duel.challenger_presence.online}
        />
        <div className="flex shrink-0 flex-col items-center gap-1.5">
          <span className="font-mono text-[12px] tracking-[0.22em] text-state">VS</span>
          {isActive && !raceStarted && startsInMs !== null ? (
            <span className="font-mono text-[34px] leading-none text-state">{Math.max(1, Math.ceil(startsInMs / 1000))}</span>
          ) : isActive && remainingMs !== null ? (
            <span className="font-mono text-[34px] leading-none">{formatCountdown(remainingMs)}</span>
          ) : (
            <span className="font-mono text-[17px] leading-none">{duelStatusWord(duel.status)}</span>
          )}
          <Eyebrow>
            {duelModeLabel[duel.mode]}
            {tierLabel && ` · ${tierLabel}`}
          </Eyebrow>
        </div>
        <Duelist
          userId={duel.opponent_id}
          nick={duel.opponent_name}
          nickname={duel.opponent_nickname}
          dan={duel.opponent_dan}
          elo={duel.opponent_rating}
          tone="state"
          mirrored
          isMe={duel.opponent_id === currentUserId}
          progress={raceStarted ? duel.opponent_progress : undefined}
          online={currentUserId === duel.opponent_id || duel.opponent_presence.online}
        />
      </div>

      {isActive && !raceStarted ? (
        <div className="flex flex-1 flex-col items-center justify-center gap-4 p-8 text-center">
          <TimerReset className="size-10 text-state" aria-hidden />
          <div>
            <Eyebrow tone="state">приготовьтесь</Eyebrow>
            <div className="mt-2 font-mono text-6xl font-bold tabular-nums">{Math.max(1, Math.ceil((startsInMs ?? 0) / 1000))}</div>
            <p className="mt-3 max-w-md text-sm text-muted-foreground">
              Условие и рабочая область откроются одновременно у обоих участников.
            </p>
          </div>
        </div>
      ) : isActive ? (
        <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
          <ConditionPanel
            task={task}
            example={example}
            eloStake={eloStake}
            history={
              <DuelEventHistory
                events={duel.events}
                challengerId={duel.challenger_id}
                challengerName={duel.challenger_name}
                opponentName={duel.opponent_name}
              />
            }
          />
          <section className="flex min-h-[420px] min-w-0 flex-1 flex-col gap-3 p-5 pb-6">
            {isCodeJudge ? (
              <CodeJudgeWork
                task={task}
                languages={languages}
                initialSubmission={initialSubmission}
                extraActions={<ConcedeButton duelId={duelId} onConceded={refreshDuel} />}
              />
            ) : (
              <SshSandboxWork
                task={task}
                initialSubmission={initialSubmission}
                extraActions={<ConcedeButton duelId={duelId} onConceded={refreshDuel} />}
              />
            )}
          </section>
        </div>
      ) : (
        <DuelOutcome duel={duel} currentUserId={currentUserId} duelId={duelId} />
      )}
    </div>
  );
}
