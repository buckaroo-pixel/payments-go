import Link from "next/link";
import { cn } from "cn";
import { requireSession } from "@/shared/session";
import { plural } from "@/shared/lib";
import { getOpsOverview, getPlatformStats } from "@/entities/ops";
import { listAdminCourseRequests } from "@/entities/course-request";
import { listDemoRequests } from "@/entities/demo-request";
import { listBugReports } from "@/entities/bug-report";
import { listAdminOrders } from "@/entities/order";
import { listAdminUsers } from "@/entities/user";
import { OpsCourseRequests, NewMaterialCard } from "@/widgets/ops-course-requests";
import { OpsQueues } from "@/widgets/ops-queues";
import { OpsPlatformStats } from "@/widgets/ops-platform-stats";
import { CatalogAlerts } from "@/widgets/ops-catalog-alerts";
import { GroupCard } from "@/widgets/group-card";
import { Card, CardContent, CardHeader, CardTitle } from "@/shared/ui/card";
import { Eyebrow } from "@/shared/ui/kit";
import { PageContainer } from "@/shared/ui";

// Заголовок страницы ("Мастерская StackForge") уже даёт Topbar по routeMeta
// (см. widgets/app-shell/model/nav) — здесь не дублируем его PageHeader'ом,
// "Что требует руки" — заголовок самой карточки.
//
// Заявки вузов — страницей (?requests_cursor=); счётчик «заявок» и карточка
// «новый материал» берутся отдельным запросом state=new: total_count — все
// новые заявки, первая — самая свежая из них, независимо от страницы списка.
// Потоки тоже приходят страницами (?groups_cursor=, по убыванию id): «Показать
// ещё» — следующая страница того же экрана, шапка и каталог считаются по всей
// базе.
// opsHref — адрес «Обзора» с курсорами обоих списков: листание потоков
// сохраняет страницу заявок и наоборот.
function opsHref({ groupsCursor, requestsCursor }: { groupsCursor?: string | number; requestsCursor?: string }) {
  const q = new URLSearchParams();
  if (groupsCursor) q.set("groups_cursor", String(groupsCursor));
  if (requestsCursor) q.set("requests_cursor", requestsCursor);
  const qs = q.toString();
  return qs ? `/admin?${qs}` : "/admin";
}

export async function OpsView({ requestsCursor, groupsCursor }: { requestsCursor?: string; groupsCursor?: string }) {
  const session = await requireSession();
  // Счётчики очередей — total_count первой страницы под фильтром; сбой одной
  // очереди не роняет обзор (её просто нет).
  const count = (p: Promise<{ total_count: number }>) => p.then((r) => r.total_count).catch(() => 0);
  const [overview, requests, newRequests, demoNew, bugsNew, ordersPending, blocked, unverified, stats] = await Promise.all([
    getOpsOverview(session.accessToken, groupsCursor),
    listAdminCourseRequests(session.accessToken, { cursor: requestsCursor }),
    listAdminCourseRequests(session.accessToken, { state: "new", limit: 1 }),
    count(listDemoRequests(session.accessToken, { state: "new" })),
    count(listBugReports(session.accessToken, { state: "new" })),
    count(listAdminOrders(session.accessToken, { status: "pending" })),
    count(listAdminUsers(session.accessToken, { status: "blocked" })),
    count(listAdminUsers(session.accessToken, { status: "unverified" })),
    // Сводка — вспомогательный блок: её сбой не роняет обзор, блока просто нет.
    getPlatformStats(session.accessToken).catch(() => null),
  ]);

  const noCheckerCount = overview.no_checker_count;
  const month = new Date().toLocaleDateString("ru-RU", { month: "long" });

  return (
    <PageContainer>
      <div className="flex min-h-0 flex-1 flex-col gap-4 xl:flex-row">
        <div className="flex min-w-0 flex-1 flex-col gap-4 xl:min-h-0">
          <Card>
            <CardContent className="flex flex-col items-start gap-5 p-5 md:flex-row md:items-center">
              <div className="min-w-0 flex-1">
                <Eyebrow tone="brand">мастерская · {month}</Eyebrow>
                <div className="mt-2 font-mono text-[19px] font-bold tracking-tight">Что требует руки</div>
                <p className="mt-1.5 font-mono text-[12px] text-muted-foreground">
                  {overview.courses_in_work} {plural(overview.courses_in_work, ["курс", "курса", "курсов"])} в
                  работе · {overview.institutions} {plural(overview.institutions, ["вуз", "вуза", "вузов"])} ·{" "}
                  {overview.catalog_tasks} {plural(overview.catalog_tasks, ["задача", "задачи", "задач"])} в
                  каталоге
                </p>
              </div>
              <div className="grid w-full shrink-0 grid-cols-4 divide-x rounded-md border md:w-auto">
                <div className="px-4 py-3">
                  <Eyebrow className="mb-1.5">без чекера</Eyebrow>
                  <div className={cn("font-mono text-[19px] leading-none", noCheckerCount > 0 && "text-state")}>
                    {noCheckerCount}
                  </div>
                </div>
                <div className="px-4 py-3">
                  <Eyebrow className="mb-1.5">заявок</Eyebrow>
                  <div className={cn("font-mono text-[19px] leading-none", newRequests.total_count > 0 && "text-state")}>
                    {newRequests.total_count}
                  </div>
                </div>
                <div className="px-4 py-3">
                  <Eyebrow className="mb-1.5">потоков</Eyebrow>
                  <div className="font-mono text-[19px] leading-none">{overview.groups_total}</div>
                </div>
                <div className="px-4 py-3">
                  <Eyebrow className="mb-1.5">курсов</Eyebrow>
                  <div className="font-mono text-[19px] leading-none">{overview.courses_in_work}</div>
                </div>
              </div>
            </CardContent>
          </Card>

          {stats && <OpsPlatformStats stats={stats} />}
          <CatalogAlerts alerts={overview.catalog_alerts} total={overview.catalog_alerts_total} />
          <OpsCourseRequests requests={requests} nextHref={(cursor) => opsHref({ groupsCursor, requestsCursor: String(cursor) })} />
        </div>

        <div className="flex w-full shrink-0 flex-col gap-4 xl:w-[340px]">
          <NewMaterialCard request={newRequests.items[0]} />
          <OpsQueues
            queues={[
              { href: "/admin/demo-requests?state=new", label: "Заявки на демо", count: demoNew },
              { href: "/admin/bug-reports?state=new", label: "Баг-репорты", count: bugsNew },
              { href: "/admin/orders?status=pending", label: "Заказы ждут оплаты", count: ordersPending },
              { href: "/admin/users?status=blocked", label: "Заблокированные пользователи", count: blocked },
              { href: "/admin/users?status=unverified", label: "Почта не подтверждена", count: unverified },
            ]}
          />
          <Card>
            <CardHeader className="p-4 pb-3">
              <CardTitle className="font-mono text-[16px] font-bold tracking-tight">Потоки вузов</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4 p-4 pt-0">
              {overview.groups.length === 0 ? (
                <p className="text-[13px] text-muted-foreground">
                  {groupsCursor ? "Дальше потоков нет." : "Потоков пока нет."}
                </p>
              ) : (
                overview.groups.map((g) => (
                  <GroupCard
                    key={g.id}
                    compact
                    group={g}
                    courseTitle={g.course_title}
                    averageProgress={g.average_progress}
                    attentionCount={g.attention_count}
                  />
                ))
              )}
              {(groupsCursor || overview.groups_next_cursor) && (
                <div className="flex justify-between gap-2 font-mono text-[12px]">
                  {groupsCursor ? (
                    <Link href={opsHref({ requestsCursor })} className="text-brand hover:opacity-80">
                      ← К началу
                    </Link>
                  ) : (
                    <span />
                  )}
                  {overview.groups_next_cursor && (
                    <Link href={opsHref({ groupsCursor: overview.groups_next_cursor, requestsCursor })} className="text-brand hover:opacity-80">
                      Показать ещё →
                    </Link>
                  )}
                </div>
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    </PageContainer>
  );
}
