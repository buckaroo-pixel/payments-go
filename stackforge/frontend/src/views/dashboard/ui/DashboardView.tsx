import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { requireSession } from "@/shared/session";
import { getMe } from "@/entities/user";
import { listMyEnrollments } from "@/entities/enrollment";
import { findNextLesson, listLessonsByCourse } from "@/entities/lesson";
import { listMyDuels } from "@/entities/duel";
import { getDuelsLeaderboard, getDojoLeaderboard } from "@/entities/leaderboard";
import { listMyActivity, getUserActivityCalendar } from "@/entities/activity";
import { getCurrentSeason } from "@/entities/season";
import { getSelfDuelPool } from "@/entities/task";
import { RankCard } from "@/widgets/rank-card";
import { CoursePath } from "@/widgets/course-path";
import { DuelChallengeCard } from "@/widgets/duel-challenge-card";
import { LeaderboardMini } from "@/widgets/leaderboard-mini";
import { ActivityFeed } from "@/widgets/activity-feed";
import { ActivityCalendarCard } from "@/widgets/activity-calendar";
import { SelfDuelCard } from "@/widgets/self-duel-card";
import { PageContainer } from "@/shared/ui";
import { Card, CardContent } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { Button } from "@/shared/ui/button";

// Главная — витрина того, что уже доказано другими экранами, новых
// сущностей не заводим (см. CLAUDE.md, "Шаг 6"): ранг/дан и дуэли — из
// /me и /duels/mine, путь — из /courses/{id}/lessons (Шаг 3), лидерборд —
// тот же виджет, что на /leaderboard, лента "Последнее в додзё" — из
// /me/activity (Волна 2, Блок 5). Аттестации нет — для неё данных не было и
// не будет (см. CLAUDE.md, "Чего делать НЕ надо").
export async function DashboardView() {
  const session = await requireSession();
  const [me, enrollments, duels, duelsLeaderboard, dojoLeaderboard, activity, season, selfDuelPool] = await Promise.all([
    getMe(session.accessToken),
    listMyEnrollments(session.accessToken),
    listMyDuels(session.accessToken),
    getDuelsLeaderboard(session.accessToken, "all", 10),
    getDojoLeaderboard(session.accessToken, "all", 1),
    listMyActivity(session.accessToken, 6),
    getCurrentSeason(session.accessToken),
    getSelfDuelPool(session.accessToken),
  ]);
  // Календарь — текущий год (UTC, как на сервере); id берём из /me.
  const calendar = await getUserActivityCalendar(session.accessToken, me.id, new Date().getUTCFullYear());

  const incomingDuel = duels.items.find((d) => d.status === "pending" && d.opponent_id === me.id) ?? null;

  // Первый день — не пустое состояние карточек с нулями, а отдельный экран:
  // ни рангового прогресса, ни курса, ни дуэлей, ни места в лидерборде (см.
  // CLAUDE.md, "Шаг 6" — "блок без данных не рендерится" в её крайней форме).
  const isFirstDay =
    enrollments.length === 0 &&
    me.rank.points === 0 &&
    !me.dan &&
    duels.items.length === 0 &&
    duelsLeaderboard.me === null &&
    dojoLeaderboard.me === null;

  if (isFirstDay) {
    return (
      <PageContainer>
        <div className="mx-auto w-full max-w-lg py-16">
          <Card>
            <CardContent className="flex flex-col items-start gap-4 p-8">
              <Eyebrow tone="brand">первый день</Eyebrow>
              <div>
                <div className="font-mono text-[21px] font-bold tracking-tight">Добро пожаловать в додзё</div>
                <p className="mt-2 text-[13.5px] text-muted-foreground">
                  Запишитесь на курс и решите первую задачу — ранг, очки додзё и место в лидерборде появятся здесь сами.
                </p>
              </div>
              <Button className="h-11 gap-2" asChild>
                <Link href="/courses">
                  Начать курс
                  <ArrowRight className="size-4" />
                </Link>
              </Button>
            </CardContent>
          </Card>
        </div>
      </PageContainer>
    );
  }

  let coursePath: React.ReactNode = null;
  if (enrollments.length > 0) {
    const byRecent = [...enrollments].sort((a, b) => b.updated_at.localeCompare(a.updated_at));
    const activeCourse = byRecent.find((e) => e.progress < 100) ?? byRecent[0];
    const secondary = enrollments.filter((e) => e.id !== activeCourse.id);

    const lessonsByCourse = await listLessonsByCourse(session.accessToken, activeCourse.course_id);
    const nextLesson = findNextLesson(lessonsByCourse.lessons);
    const completed =
      !nextLesson && lessonsByCourse.course_tasks_total > 0 && lessonsByCourse.course_tasks_passed >= lessonsByCourse.course_tasks_total;

    coursePath = <CoursePath activeCourse={activeCourse} nextLesson={nextLesson} completed={completed} secondary={secondary} />;
  }

  return (
    <PageContainer>
      {/* На xl — сетка из двух колонок: «Ранг» и правый верх («Задача на
          вырост», входящий вызов) делят одну строку и потому равны по высоте;
          ниже — «Путь по курсу»/лента и лидерборд. На узких экранах — одна
          колонка в порядке DOM. */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1fr)_330px]">
        <RankCard
          className="h-full xl:col-start-1 xl:row-start-1"
          rank={me.rank}
          dan={me.dan}
          duelRating={me.duel_rating}
          duelWins={me.duel_wins}
          duelLosses={me.duel_losses}
          dojoSolved={dojoLeaderboard.me?.solved ?? 0}
        />
        <div className="flex min-w-0 flex-col gap-4 xl:col-start-1 xl:row-start-2">
          {coursePath}
          {activity.items.length > 0 && <ActivityFeed items={activity.items} />}
        </div>
        <div className="flex flex-col gap-4 xl:col-start-2 xl:row-start-1">
          {incomingDuel && <DuelChallengeCard duel={incomingDuel} />}
          <SelfDuelCard pool={selfDuelPool} className="flex-1" />
        </div>
        <div className="xl:col-start-2 xl:row-start-2">
          <LeaderboardMini duels={duelsLeaderboard} season={season} />
        </div>
      </div>
      {calendar.total > 0 && (
        <div className="mt-4">
          <ActivityCalendarCard calendar={calendar} />
        </div>
      )}
    </PageContainer>
  );
}
