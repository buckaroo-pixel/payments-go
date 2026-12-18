import Link from "next/link";
import { redirect } from "next/navigation";
import { Search, Users } from "lucide-react";
import { requireSession, isStaff } from "@/shared/session";
import { resolveRole } from "@/widgets/app-shell/model/nav";
import { listGroups } from "@/entities/group";
import { listCourses } from "@/entities/course";
import { GroupCard } from "@/widgets/group-card";
import { CreateGroupDialog, type CourseOption } from "@/features/manage-group";
import { EmptyState, PageContainer, PageHeader } from "@/shared/ui";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";

const ANY = "all";

// Учитель — свои потоки (ListPage → ListByOwnerPage на бэкенде); ровно один поток —
// сразу на него, без промежуточного списка из одной карточки (это и есть
// его домашний экран, см. widgets/app-shell/model/nav, HOME_ROUTE.teacher).
// Админ видит список всегда, даже если поток ровно один — это обзор
// платформы, не рабочий стол одного конкретного потока; у него же
// единственный ember экрана — «Новый поток».
//
// Список — страница (общая пагинация core-api, порядок заведения); дальше —
// «Показать ещё» через ?cursor=, как у ростера курса.
//
// Поиск по названию/вузу (`?q=`) и курс (`?course_id=`) — GET-форма, отбор
// делает core-api; «Показать ещё» сохраняет фильтры.
export async function GroupsView({ cursor, q, courseId }: { cursor?: string; q?: string; courseId?: string }) {
  const session = await requireSession();
  if (!isStaff(session)) redirect("/");

  const role = resolveRole(session);
  const isAdmin = role === "admin";
  const query = (q ?? "").trim().slice(0, 100);
  const courseFilter = courseId && /^\d+$/.test(courseId) ? courseId : "";
  const filtered = query !== "" || courseFilter !== "";
  const [groups, courses] = await Promise.all([
    listGroups(session.accessToken, { cursor, q: query || undefined, courseId: courseFilter || undefined }),
    listCourses(session.accessToken).catch(() => []),
  ]);

  if (role === "teacher" && !cursor && !filtered && groups.total_count === 1) {
    redirect(`/groups/${groups.items[0].id}`);
  }

  // Архивные курсы отсеиваются здесь, на сервере: новый поток на архивном
  // курсе core-api всё равно не заведёт, предлагать его в списке незачем.
  const courseOptions: CourseOption[] = courses
    .filter((c) => c.state !== "archived")
    .map((c) => ({ id: c.id, title: c.title, draft: c.state === "draft" }));
  const createAction = isAdmin ? <CreateGroupDialog courses={courseOptions} /> : undefined;

  const nextParams = new URLSearchParams({
    ...(query ? { q: query } : {}),
    ...(courseFilter ? { course_id: courseFilter } : {}),
    ...(groups.next_cursor ? { cursor: String(groups.next_cursor) } : {}),
  });

  // Фильтры нужны, когда есть что отбирать: больше одного потока или уже включённый отбор.
  const showFilters = filtered || groups.total_count > 1;

  return (
    <PageContainer>
      {showFilters && (
        <form method="get" action="/groups" className="mb-4 flex flex-wrap items-center gap-2">
          <Input name="q" defaultValue={query} placeholder="название или вуз" className="h-9 w-56 font-mono text-[12px]" aria-label="Поиск по потокам" />
          <Select name="course_id" defaultValue={courseFilter || ANY}>
            <SelectTrigger className="h-9 w-56 font-mono text-[12px]" aria-label="Курс">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value={ANY} className="font-mono text-[12px]">
                любой курс
              </SelectItem>
              {courses.map((c) => (
                <SelectItem key={c.id} value={String(c.id)} className="font-mono text-[12px]">
                  {c.title}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button type="submit" variant="outline" size="sm" className="h-9 gap-1.5">
            <Search className="size-3.5" />
            Найти
          </Button>
          {filtered && (
            <Link href="/groups" className="font-mono text-[12px] text-brand hover:underline">
              Сбросить
            </Link>
          )}
        </form>
      )}
      {groups.items.length === 0 && filtered ? (
        <EmptyState
          icon={Search}
          title="Потоков по запросу нет"
          description="Измените поиск или курс — или сбросьте фильтр."
        />
      ) : groups.items.length === 0 ? (
        <EmptyState
          icon={Users}
          title="Потоков пока нет"
          description={
            isAdmin
              ? "Поток — группа вуза на одном курсе со своим преподавателем. Заведите первый, студентов добавите на его экране."
              : "Вам пока не назначили ни одного потока."
          }
          action={createAction}
        />
      ) : (
        <>
          {createAction && <PageHeader actions={createAction} />}
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {groups.items.map((g) => (
              <GroupCard key={g.id} group={g} />
            ))}
          </div>
          {groups.next_cursor && (
            <div className="mt-4 text-right">
              <Link href={`/groups?${nextParams}`} className="text-sm text-brand hover:opacity-80">
                Показать ещё →
              </Link>
            </div>
          )}
        </>
      )}
    </PageContainer>
  );
}
