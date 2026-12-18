"use client";

import { useCallback, useMemo } from "react";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { BookOpen, ChevronDown, Search } from "lucide-react";
import { courseStateLabel, formatPrice, type AdminCourseOverview, type CourseState } from "@/entities/course/model/types";
import { CourseStateBadge } from "@/entities/course/ui/CourseStateBadge";
import { plural } from "@/shared/lib";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Card, CardContent, CardHeader } from "@/shared/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/shared/ui/dropdown-menu";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/shared/ui/table";
import { Eyebrow } from "@/shared/ui/kit";
import { EmptyState } from "@/shared/ui";
import { CreateCourseButton, ImportCourseButton } from "@/features/manage-course";
import { LocalDateTime } from "@/shared/ui/LocalDateTime";

const COURSE_FORMS: [string, string, string] = ["курс", "курса", "курсов"];
const LESSON_FORMS: [string, string, string] = ["урок", "урока", "уроков"];
const TASK_FORMS: [string, string, string] = ["задача", "задачи", "задач"];

type StateFilter = "all" | CourseState;

const STATE_FILTERS: { key: StateFilter; label: string }[] = [
  { key: "all", label: "любое состояние" },
  { key: "draft", label: courseStateLabel.draft },
  { key: "live", label: courseStateLabel.live },
  { key: "archived", label: courseStateLabel.archived },
];

const STATE_FILTER_KEYS = new Set<StateFilter>(STATE_FILTERS.map((f) => f.key));

type AudienceFilter = "all" | "platform" | "university";

const AUDIENCE_FILTERS: { key: AudienceFilter; label: string }[] = [
  { key: "all", label: "любая аудитория" },
  { key: "platform", label: "платформенные" },
  { key: "university", label: "курсы вуза" },
];

type CourseSort = "default" | "updated" | "title" | "lessons" | "tasks";

const COURSE_SORTS: { key: CourseSort; label: string }[] = [
  { key: "default", label: "порядок платформы" },
  { key: "updated", label: "недавно изменённые" },
  { key: "title", label: "по названию" },
  { key: "lessons", label: "больше уроков" },
  { key: "tasks", label: "больше задач" },
];

const COURSE_SORT_KEYS = new Set<CourseSort>(COURSE_SORTS.map((f) => f.key));

const AUDIENCE_FILTER_KEYS = new Set<AudienceFilter>(AUDIENCE_FILTERS.map((f) => f.key));

// Фильтр — в адресе (?state=), не в локальном состоянии: иначе он слетает
// при обновлении страницы и не переживает "назад" в браузере.
// platformNote — у платформенного курса потоков нет: показываем, как он продаётся.
function platformNote(priceRub: number) {
  return `самостоятельный · ${formatPrice(priceRub)}`;
}

export function AdminCoursesTable({ courses }: { courses: AdminCourseOverview[] }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const raw = searchParams.get("state");
  const filter: StateFilter = raw && STATE_FILTER_KEYS.has(raw as StateFilter) ? (raw as StateFilter) : "all";

  const rawAudience = searchParams.get("audience");
  const audience: AudienceFilter =
    rawAudience && AUDIENCE_FILTER_KEYS.has(rawAudience as AudienceFilter) ? (rawAudience as AudienceFilter) : "all";
  const query = searchParams.get("q") ?? "";
  const rawSort = searchParams.get("sort");
  const sort: CourseSort = rawSort && COURSE_SORT_KEYS.has(rawSort as CourseSort) ? (rawSort as CourseSort) : "default";

  // Все три фильтра — в адресе: переживают обновление и «назад».
  const setParam = useCallback(
    (key: string, value: string | null) => {
      const params = new URLSearchParams(searchParams);
      if (value) params.set(key, value);
      else params.delete(key);
      const qs = params.toString();
      router.replace(qs ? `${pathname}?${qs}` : pathname, { scroll: false });
    },
    [pathname, router, searchParams],
  );
  const setFilter = (next: StateFilter) => setParam("state", next === "all" ? null : next);
  const setAudience = (next: AudienceFilter) => setParam("audience", next === "all" ? null : next);
  const setSort = (next: CourseSort) => setParam("sort", next === "default" ? null : next);

  const inStreams = courses.filter((c) => c.streams.length > 0).length;
  const filtered = useMemo(
    () => {
      const q = query.trim().toLowerCase();
      const list = courses.filter(
        (c) =>
          (filter === "all" || c.state === filter) &&
          (audience === "all" || c.audience === audience) &&
          (q === "" || c.title.toLowerCase().includes(q) || c.streams.some((s) => s.toLowerCase().includes(q))),
      );
      // Порядок — просмотровый над уже полученным списком (как и фильтры выше);
      // «порядок платформы» оставляет ответ сервера как есть.
      switch (sort) {
        case "updated":
          return list.sort((a, b) => b.updated_at.localeCompare(a.updated_at));
        case "title":
          return list.sort((a, b) => a.title.localeCompare(b.title, "ru"));
        case "lessons":
          return list.sort((a, b) => b.lessons_count - a.lessons_count || a.title.localeCompare(b.title, "ru"));
        case "tasks":
          return list.sort((a, b) => b.tasks_count - a.tasks_count || a.title.localeCompare(b.title, "ru"));
        default:
          return list;
      }
    },
    [courses, filter, audience, query, sort],
  );

  return (
    <Card className="min-w-0">
      <CardHeader className="flex-col gap-3 space-y-0 px-4 py-3 lg:flex-row lg:items-center lg:justify-between">
        <Eyebrow>
          {filtered.length === courses.length
            ? `${courses.length} ${plural(courses.length, COURSE_FORMS)} · ${inStreams} в потоках`
            : `${filtered.length} из ${courses.length}`}
        </Eyebrow>
        <div className="flex flex-wrap items-center gap-2">
          <div className="relative">
            <Search className="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              value={query}
              onChange={(e) => setParam("q", e.target.value || null)}
              placeholder="Название или поток"
              aria-label="Поиск по курсам"
              className="h-9 w-48 pl-8 font-mono text-[12px]"
            />
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm" className="h-9 gap-1.5 font-mono text-[12px]">
                {AUDIENCE_FILTERS.find((f) => f.key === audience)?.label}
                <ChevronDown className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuRadioGroup value={audience} onValueChange={(v) => setAudience(v as AudienceFilter)}>
                {AUDIENCE_FILTERS.map((f) => (
                  <DropdownMenuRadioItem key={f.key} value={f.key}>
                    {f.label}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm" className="h-9 gap-1.5 font-mono text-[12px]">
                {STATE_FILTERS.find((f) => f.key === filter)?.label}
                <ChevronDown className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuRadioGroup value={filter} onValueChange={(v) => setFilter(v as StateFilter)}>
                {STATE_FILTERS.map((f) => (
                  <DropdownMenuRadioItem key={f.key} value={f.key}>
                    {f.label}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="sm" className="h-9 gap-1.5 font-mono text-[12px]">
                {COURSE_SORTS.find((f) => f.key === sort)?.label}
                <ChevronDown className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuRadioGroup value={sort} onValueChange={(v) => setSort(v as CourseSort)}>
                {COURSE_SORTS.map((f) => (
                  <DropdownMenuRadioItem key={f.key} value={f.key}>
                    {f.label}
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
          <ImportCourseButton />
          <CreateCourseButton />
        </div>
      </CardHeader>
      <CardContent className="p-0">
        {courses.length === 0 ? (
          <EmptyState icon={BookOpen} title="Курсов пока нет" description="Соберите первый курс по материалам вуза." />
        ) : filtered.length === 0 ? (
          <EmptyState
            icon={BookOpen}
            title="По этому фильтру ничего нет"
            description="Измените поиск, аудиторию или состояние."
            className="border-0"
          />
        ) : (
          <Table>
            <TableHeader>
              <TableRow className="hover:bg-transparent">
                <TableHead className="h-9 pl-4">
                  <Eyebrow>курс</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 lg:table-cell">
                  <Eyebrow>потоки</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 w-36 sm:table-cell">
                  <Eyebrow>содержимое</Eyebrow>
                </TableHead>
                <TableHead className="h-9 w-28">
                  <Eyebrow>состояние</Eyebrow>
                </TableHead>
                <TableHead className="hidden h-9 w-32 pr-4 text-right md:table-cell">
                  <Eyebrow className="text-right">изменён</Eyebrow>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {filtered.map((c) => (
                <TableRow key={c.id} className="cursor-pointer">
                  <TableCell className="pl-4">
                    <Link href={`/admin/courses/${c.id}`} className="block">
                      <div className="text-[14px]">{c.title}</div>
                      <div className="mt-1 font-mono text-[11.5px] text-muted-foreground lg:hidden">
                        {c.audience === "platform" ? platformNote(c.price_rub) : c.streams.length > 0 ? c.streams.join(", ") : "потоков нет"}
                      </div>
                    </Link>
                  </TableCell>
                  <TableCell className="hidden font-mono text-[12px] text-muted-foreground lg:table-cell">
                    <Link href={`/admin/courses/${c.id}`} className="block">
                      {c.audience === "platform" ? platformNote(c.price_rub) : c.streams.length > 0 ? c.streams.join(", ") : "потоков нет"}
                    </Link>
                  </TableCell>
                  <TableCell className="hidden whitespace-nowrap font-mono text-[12px] text-muted-foreground sm:table-cell">
                    <Link href={`/admin/courses/${c.id}`} className="block">
                      {c.lessons_count} {plural(c.lessons_count, LESSON_FORMS)} · {c.tasks_count}{" "}
                      {plural(c.tasks_count, TASK_FORMS)}
                    </Link>
                  </TableCell>
                  <TableCell>
                    <Link href={`/admin/courses/${c.id}`} className="block">
                      <CourseStateBadge state={c.state} />
                    </Link>
                  </TableCell>
                  <TableCell className="hidden whitespace-nowrap pr-4 text-right font-mono text-[12px] text-muted-foreground md:table-cell">
                    <Link href={`/admin/courses/${c.id}`} className="block">
                      <LocalDateTime value={c.updated_at} options={{ day: "numeric", month: "long" }} />
                    </Link>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  );
}
