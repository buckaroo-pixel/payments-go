import Link from "next/link";
import { notFound } from "next/navigation";
import { CalendarDays, Sprout, X } from "lucide-react";
import { requireSession } from "@/shared/session";
import { CoreApiError } from "@/shared/api";
import { getMe, getPublicProfile, getSolvedStats } from "@/entities/user";
import { getUserActivityCalendar, listUserActivity } from "@/entities/activity";
import { UserAvatar } from "@/entities/avatar";
import { branchLabel, difficultyLabel, listDuelTasks, type Difficulty, type TaskType } from "@/entities/task";
import { ChallengeButton } from "@/features/challenge-to-duel";
import { ActivityCalendarCard } from "@/widgets/activity-calendar";
import { ActivityTimeline } from "@/widgets/activity-feed";
import { PageTitle } from "@/widgets/app-shell";
import { EmptyState, Markdown, PageContainer } from "@/shared/ui";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Card, CardContent } from "@/shared/ui/card";
import { Progress } from "@/shared/ui/progress";
import { Separator } from "@/shared/ui/separator";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/shared/ui/tooltip";
import { Eyebrow } from "@/shared/ui/kit";

const roleLabel: Record<string, string> = {
  teacher: "преподаватель",
  admin: "администратор",
};

const dayTitle = new Intl.DateTimeFormat("ru-RU", {
  day: "numeric",
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});
const sinceFormat = new Intl.DateTimeFormat("ru-RU", {
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});

function SideStat({ label, value, accent }: { label: string; value: string; accent?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className={accent ? "text-brand" : undefined}>{value}</dd>
    </div>
  );
}

function ShareRow({ label, count, total }: { label: string; count: number; total: number }) {
  return (
    <div>
      <div className="mb-1.5 flex justify-between font-mono text-[12px]">
        <span className="text-muted-foreground">{label}</span>
        <span>{count}</span>
      </div>
      <Progress value={total ? Math.round((count / total) * 100) : 0} className="h-1.5" />
    </div>
  );
}

// UserProfileView — публичный профиль в духе GitHub: слева колонка личности
// (аватар, имя и ник, действие, «о себе», ранг, сведения и ключевые
// показатели), справа — календарь активности, решённое по сложности и ветке,
// лента. Блок без данных не рисуется; у человека без единого события справа —
// одно пустое состояние вместо нулей.
export async function UserProfileView({ nickname, year, day }: { nickname: string; year?: number; day?: string }) {
  const session = await requireSession();
  let profile;
  try {
    profile = await getPublicProfile(session.accessToken, nickname);
  } catch (err) {
    if (err instanceof CoreApiError && err.status === 404) notFound();
    throw err;
  }

  const currentYear = new Date().getUTCFullYear();
  const createdYear = Math.min(currentYear, new Date(profile.created_at).getUTCFullYear());
  const selectedYear = year && year >= createdYear && year <= currentYear ? year : currentYear;
  const years = Array.from({ length: currentYear - createdYear + 1 }, (_, index) => currentYear - index);

  // Выбранный день календаря (?day=ГГГГ-ММ-ДД) — только внутри показанного года.
  const selectedDay = day && /^\d{4}-\d{2}-\d{2}$/.test(day) && day.startsWith(`${selectedYear}-`) ? day : undefined;

  const [me, calendar, solved, activity, dayActivity] = await Promise.all([
    getMe(session.accessToken),
    getUserActivityCalendar(session.accessToken, profile.id, selectedYear),
    getSolvedStats(session.accessToken, profile.id),
    listUserActivity(session.accessToken, profile.id, 30),
    selectedDay ? listUserActivity(session.accessToken, profile.id, 50, selectedDay) : Promise.resolve(null),
  ]);
  const own = me.id === profile.id;
  const duelTasks = own ? [] : await listDuelTasks(session.accessToken);

  const duelsPlayed = profile.duel_wins + profile.duel_losses;
  const nothingYet = calendar.total === 0 && solved.total === 0 && duelsPlayed === 0 && activity.items.length === 0;
  const showName = profile.display_name !== profile.nickname;

  return (
    <PageContainer>
      <PageTitle crumb="додзё / профиль" title={`@${profile.nickname}`} />
      {/* Раскладка как у GitHub: слева личность (аватар, имя, «о себе», действие,
          сведения), справа содержимое. Ниже lg колонки встают друг под другом. */}
      <div className="grid min-w-0 grid-cols-1 items-start gap-6 lg:grid-cols-[280px_minmax(0,1fr)]">
        <aside className="flex min-w-0 flex-col gap-4">
          <div className="flex justify-center lg:justify-start">
            <UserAvatar userId={profile.id} size={96} frame={profile.frame} alt={`Аватар @${profile.nickname}`} />
          </div>
          <div className="min-w-0">
            <h1 className="break-words font-mono text-[21px] font-bold leading-tight tracking-tight">
              {showName ? profile.display_name : `@${profile.nickname}`}
            </h1>
            {showName && <p className="break-all font-mono text-[15px] text-muted-foreground">@{profile.nickname}</p>}
          </div>
          {own ? (
            <Button variant="outline" asChild className="w-full">
              <Link href="/profile">Редактировать профиль</Link>
            </Button>
          ) : (
            <ChallengeButton opponentId={profile.id} opponentNickname={profile.nickname} tasks={duelTasks} trigger="button" />
          )}
          {profile.bio && <Markdown size="sm">{profile.bio}</Markdown>}
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant="outline" className="font-mono text-[11px] font-normal">
              {profile.rank.kyu} кю
            </Badge>
            {profile.dan && (
              <Badge variant="outline" className="border-brand/40 font-mono text-[11px] font-normal text-brand">
                {profile.dan.dan} дан
              </Badge>
            )}
            {roleLabel[profile.role] && (
              <Badge variant="outline" className="font-mono text-[11px] font-normal text-muted-foreground">
                {roleLabel[profile.role]}
              </Badge>
            )}
          </div>
          <span className="flex items-center gap-1.5 text-[13px] text-muted-foreground">
            <CalendarDays className="size-3.5 shrink-0" aria-hidden />
            на платформе с {sinceFormat.format(new Date(profile.created_at))}
          </span>
          <Separator />
          <dl className="flex flex-col gap-2.5 font-mono text-[13px]">
            <SideStat label="очки додзё" value={String(profile.rank.points)} />
            <SideStat label="решено задач" value={String(solved.total)} />
            <SideStat label="рейтинг Эло" value={String(profile.duel_rating)} accent={!!profile.dan} />
            <SideStat label="дуэли" value={`${profile.duel_wins} — ${profile.duel_losses}`} />
          </dl>
        </aside>

        <div className="flex min-w-0 flex-col gap-6">
          {nothingYet ? (
            <EmptyState
              icon={Sprout}
              title={own ? "Ваш путь только начинается" : `@${profile.nickname} только начинает путь`}
              description={
                own
                  ? "Решённые задачи, дуэли и закрытые уроки появятся здесь — и в календаре за год."
                  : "Ни одной решённой задачи и дуэли пока нет — можно стать первым соперником."
              }
              action={
                own ? (
                  <Button variant="outline" asChild>
                    <Link href="/missions">К миссиям</Link>
                  </Button>
                ) : undefined
              }
            />
          ) : (
            <>
              <ActivityCalendarCard
                calendar={calendar}
                years={years}
                profileHref={`/users/${encodeURIComponent(profile.nickname)}`}
                selectedDay={selectedDay}
              />
              {solved.total > 0 && (
                <Card>
                  <CardContent className="grid grid-cols-1 gap-6 p-5 sm:grid-cols-2">
                    <div>
                      <Eyebrow className="mb-3">по сложности</Eyebrow>
                      <div className="flex flex-col gap-3">
                        {solved.by_difficulty.map((d) => (
                          <ShareRow key={d.key} label={difficultyLabel[d.key as Difficulty] ?? d.key} count={d.count} total={solved.total} />
                        ))}
                      </div>
                    </div>
                    {solved.by_branch.length > 0 && (
                      <div>
                        <Eyebrow className="mb-3">по веткам</Eyebrow>
                        <div className="flex flex-col gap-3">
                          {solved.by_branch.map((b) => (
                            <ShareRow key={b.key} label={branchLabel[b.key as TaskType] ?? b.key} count={b.count} total={solved.total} />
                          ))}
                        </div>
                      </div>
                    )}
                  </CardContent>
                </Card>
              )}
              {selectedDay && dayActivity ? (
                <ActivityTimeline
                  items={dayActivity.items}
                  title={`Активность · ${dayTitle.format(new Date(`${selectedDay}T00:00:00Z`))}`}
                  emptyText="В этот день событий не было."
                  actions={
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Button asChild variant="ghost" size="icon" className="size-8 text-muted-foreground hover:text-foreground">
                          <Link
                            href={`/users/${encodeURIComponent(profile.nickname)}?year=${selectedYear}`}
                            replace
                            scroll={false}
                            aria-label="Сбросить выбор дня"
                          >
                            <X className="size-4" />
                          </Link>
                        </Button>
                      </TooltipTrigger>
                      <TooltipContent>Сбросить выбор дня</TooltipContent>
                    </Tooltip>
                  }
                />
              ) : (
                activity.items.length > 0 && <ActivityTimeline items={activity.items} title="История" />
              )}
            </>
          )}
        </div>
      </div>
    </PageContainer>
  );
}
