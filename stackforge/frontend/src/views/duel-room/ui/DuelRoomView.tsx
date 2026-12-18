import Link from "next/link";
import { PageTitle } from "@/widgets/app-shell";
import { notFound } from "next/navigation";
import { Swords } from "lucide-react";
import { requireSession } from "@/shared/session";
import { getDuel, duelStatusLabel } from "@/entities/duel";
import { getMe } from "@/entities/user";
import { getTask, listTaskLanguages, listTestCases } from "@/entities/task";
import { getLatestSubmissionForTask } from "@/entities/submission";
import { CoreApiError } from "@/shared/api";
import { DuelLobby, DuelRace } from "@/widgets/duel-room";
import { EmptyState } from "@/shared/ui";

// Комната дуэли — FULL_BLEED, без PageContainer и без .blueprint на всю
// страницу (сетка — только под условием, см. DuelRace), как урок (см.
// CLAUDE.md, "Каркас"). Активная гонка и разобранный итог — в DuelRace;
// pending/declined/cancelled/expired без гонки честно не рисуем.
export async function DuelRoomView({ duelId }: { duelId: string }) {
  const session = await requireSession();

  let duel: Awaited<ReturnType<typeof getDuel>>;
  try {
    duel = await getDuel(session.accessToken, duelId);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  const me = await getMe(session.accessToken);
  if (me.id !== duel.challenger_id && me.id !== duel.opponent_id) notFound();

  // expired без started_at — истёк именно вызов, а не уже начавшаяся гонка.
  const invitationEnded = duel.status === "declined" || duel.status === "cancelled" || (duel.status === "expired" && !duel.started_at);
  if (invitationEnded) {
    return (
      <>
        <PageTitle crumb="додзё / поединок" title="Дуэль не состоялась" />
        <div className="flex min-h-0 flex-1 items-center justify-center p-8">
          <EmptyState
            icon={Swords}
            title={`Вызов ${duelStatusLabel[duel.status]}`}
            description="Гонка не началась, поэтому результат и рейтинг не изменились."
            action={
              <Link href="/duels" className="text-sm text-brand hover:opacity-80">
                К списку дуэлей →
              </Link>
            }
          />
        </div>
      </>
    );
  }

  const task = await getTask(session.accessToken, duel.task_id);

  const waitingForStart =
    duel.status === "active" &&
    !!duel.started_at &&
    new Date(duel.started_at).getTime() > new Date(duel.server_time).getTime();
  if (duel.status === "pending" || waitingForStart) {
    return (
      <>
        <PageTitle crumb="додзё / поединок" title={waitingForStart ? "Дуэль начинается" : "Ожидание дуэли"} />
        <DuelLobby
          initialDuel={duel}
          currentUserId={me.id}
          task={{ id: task.id, title: task.title, type: task.type }}
        />
      </>
    );
  }

  // active и finished/expired после старта рендерит DuelRace: разница
  // между ними — статус, который он поллит сам.
  // Только попытка этой гонки: решение, сданное до старта дуэли (задача уже
  // могла быть решена в миссиях), в редактор и панель тестов не попадает.
  const latest = await getLatestSubmissionForTask(session.accessToken, task.id);
  const raceStart = duel.started_at ? new Date(duel.started_at).getTime() : null;
  const initialSubmission = latest && raceStart !== null && new Date(latest.created_at).getTime() >= raceStart ? latest : null;
  // Пример в условии — первый видимый (не hidden) тест-кейс задачи, не
  // выдуманный текст: у ssh_sandbox тест-кейсов нет вовсе, там примера не будет.
  const testCases = task.type === "code_judge" ? await listTestCases(session.accessToken, task.id) : [];
  const example = testCases.find((tc) => !tc.hidden) ?? null;
  // Язык решения в дуэли выбирается, как в миссиях: белый список сервера.
  const languages = task.type === "code_judge" ? await listTaskLanguages(session.accessToken, task.id) : [];

  return (
    <>
      <PageTitle crumb="додзё / поединок" title={duel.mode === "ranked" ? "Рейтинговая дуэль" : "Дружеская дуэль"} />
      <DuelRace
      duelId={duel.id}
      initialDuel={duel}
      task={task}
      initialSubmission={initialSubmission}
      currentUserId={me.id}
      example={example}
      languages={languages}
    />
    </>
  );
}
