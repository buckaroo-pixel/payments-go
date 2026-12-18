import { cn } from "cn";
import { PageContainer } from "./PageContainer";
import { Card, CardContent } from "./card";
import { Skeleton } from "./skeleton";
import { EditorSkeleton } from "./EditorSkeleton";

// Скелетоны экранов по форме реального контента (CLAUDE.md, «Состояния»):
// у каждого маршрута свой loading.tsx из этих блоков, чтобы при подгрузке
// ничего не прыгало, а вложенный экран не показывал чужой скелетон родителя.

/** Узкая страница-стопка: ссылка назад, заголовок, описание, строки списка. */
export function StackPageSkeleton({ className, rows = 5, back = true }: { className?: string; rows?: number; back?: boolean }) {
  return (
    <PageContainer className={cn("max-w-3xl", className)}>
      {back && <Skeleton className="mb-4 h-4 w-32" />}
      <Skeleton className="h-7 w-64" />
      <Skeleton className="mt-2 mb-6 h-4 w-80 max-w-full" />
      <ListRowsSkeleton rows={rows} />
    </PageContainer>
  );
}

/** Строки списка в рамке — уроки, задачи, дуэли, сабмиты. */
export function ListRowsSkeleton({ rows = 5 }: { rows?: number }) {
  return (
    <div className="flex flex-col gap-2">
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="flex items-center justify-between gap-4 rounded-lg border bg-surface px-4 py-3">
          <div className="min-w-0 flex-1 space-y-2">
            <Skeleton className="h-4 w-48 max-w-full" />
            <Skeleton className="h-3 w-24" />
          </div>
          <Skeleton className="h-4 w-12" />
        </div>
      ))}
    </div>
  );
}

/** Сетка высоких карточек — витрина курсов: обложка, описание, прогресс, подвал. */
export function CardGridSkeleton({ count = 4 }: { count?: number }) {
  return (
    <PageContainer>
      <Skeleton className="mb-3 h-3 w-28" />
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
        {Array.from({ length: count }).map((_, i) => (
          <Card key={i} className="min-h-[390px] overflow-hidden">
            <Skeleton className="h-32 w-full rounded-none" />
            <CardContent className="space-y-4 p-5">
              <Skeleton className="h-5 w-48 max-w-full" />
              <div className="space-y-2">
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-4 w-4/5" />
              </div>
            </CardContent>
            <div className="flex items-center justify-between gap-4 border-t px-5 py-3">
              <Skeleton className="h-3 w-32" />
              <Skeleton className="h-8 w-24" />
            </div>
          </Card>
        ))}
      </div>
    </PageContainer>
  );
}

/** Дуэли: сводка рейтинга и строки списка с аватаром соперника. */
export function DuelListSkeleton({ rows = 5 }: { rows?: number }) {
  return (
    <PageContainer className="mx-auto max-w-3xl">
      <Card className="mb-6">
        <div className="grid grid-cols-3 divide-x">
          {Array.from({ length: 3 }).map((_, i) => (
            <div key={i} className="space-y-2 px-4 py-3">
              <Skeleton className="h-3 w-20" />
              <Skeleton className="h-5 w-14" />
            </div>
          ))}
        </div>
      </Card>
      <div className="flex-[1_0_auto] divide-y overflow-hidden rounded-xl border bg-card md:min-h-0 md:flex-1">
        {Array.from({ length: rows }).map((_, i) => (
          <div key={i} className="flex items-center gap-4 p-4">
            <Skeleton className="mx-2 size-8 shrink-0" />
            <div className="min-w-0 flex-1 space-y-2">
              <Skeleton className="h-4 w-40 max-w-full" />
              <Skeleton className="h-3 w-56 max-w-full" />
            </div>
            <Skeleton className="h-4 w-20" />
          </div>
        ))}
      </div>
    </PageContainer>
  );
}

export function CourseDetailSkeleton() {
  return (
    <PageContainer>
      <Card className="mb-8 overflow-hidden">
        <div className="grid lg:grid-cols-[minmax(0,1.5fr)_minmax(300px,0.5fr)]">
          <CardContent className="space-y-4 p-6 sm:p-8">
            <Skeleton className="size-10" />
            <Skeleton className="h-10 w-3/4 max-w-xl" />
            <Skeleton className="h-4 w-full max-w-3xl" />
            <Skeleton className="h-4 w-2/3 max-w-2xl" />
          </CardContent>
          <CardContent className="space-y-4 border-t p-6 sm:p-8 lg:border-l lg:border-t-0">
            <Skeleton className="h-8 w-24" />
            <Skeleton className="h-2 w-full" />
            <Skeleton className="h-11 w-full" />
          </CardContent>
        </div>
        <div className="grid grid-cols-2 divide-x border-t">
          {Array.from({ length: 2 }).map((_, i) => <Skeleton key={i} className="m-4 h-8" />)}
        </div>
      </Card>
      <div className="grid grid-cols-1 gap-8 lg:grid-cols-[minmax(0,2fr)_minmax(280px,1fr)]">
        <div>
          <Skeleton className="mb-4 h-5 w-32" />
          <ListRowsSkeleton rows={4} />
        </div>
        <div>
          <Skeleton className="mb-4 h-5 w-28" />
          <ListRowsSkeleton rows={3} />
        </div>
      </div>
    </PageContainer>
  );
}

/**
 * Урок (full-bleed): полоса урока (оглавление + шаги) и ниже шаг — колонка
 * теории или рабочее место задачи (как у страницы задачи). Шаг известен,
 * только если он уже в адресе (`?step=`); без него рисуем «Теорию» — с неё
 * урок открывается чаще.
 */
export function LessonSkeleton({ step = "theory" }: { step?: "theory" | "task" }) {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex h-12 shrink-0 items-center justify-between gap-3 border-b bg-card px-4">
        <Skeleton className="h-4 w-28" />
        <Skeleton className="h-9 w-48" />
      </div>
      {step === "task" ? <TaskPageSkeleton /> : <LessonTheorySkeleton />}
    </div>
  );
}

function LessonTheorySkeleton() {
  return (
    <div className="mx-auto flex w-full min-w-0 max-w-[70ch] flex-col gap-3 px-5 pt-7 md:px-7">
      <Skeleton className="h-3 w-56 max-w-full" />
      <Skeleton className="h-9 w-80 max-w-full" />
      <Skeleton className="mt-2 h-4 w-full" />
      <Skeleton className="h-4 w-full" />
      <Skeleton className="h-4 w-11/12" />
      <Skeleton className="h-4 w-2/3" />
      <Skeleton className="mt-3 h-4 w-full" />
      <Skeleton className="h-4 w-5/6" />
    </div>
  );
}

/** Дуэль (full-bleed): полоса соперников с таймером, условие и редактор. */
export function DuelSkeleton() {
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex shrink-0 items-center gap-6 border-b bg-card px-8 py-4 md:h-[116px] md:py-0">
        <div className="flex flex-1 items-center gap-3">
          <Skeleton className="size-10" />
          <Skeleton className="h-4 w-32" />
        </div>
        <Skeleton className="h-9 w-24" />
        <div className="flex flex-1 flex-row-reverse items-center gap-3">
          <Skeleton className="size-10" />
          <Skeleton className="h-4 w-32" />
        </div>
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-4 p-5 xl:flex-row">
        <div className="flex flex-1 flex-col gap-3">
          <Skeleton className="h-6 w-64" />
          <Skeleton className="h-4 w-full max-w-lg" />
          <Skeleton className="h-4 w-2/3 max-w-md" />
        </div>
        <Skeleton className="h-72 w-full xl:w-[520px]" />
      </div>
    </div>
  );
}

/** Рейка тредов Stacky (скрыта ниже lg, как в реальном экране). */
export function StackyRailSkeleton() {
  return (
    <div className="hidden h-full w-70 shrink-0 flex-col gap-2 border-r p-3 lg:flex">
      <Skeleton className="h-8 w-full" />
      <Skeleton className="h-8 w-full" />
      <Skeleton className="h-8 w-5/6" />
      <Skeleton className="h-8 w-full" />
    </div>
  );
}

/** Контент справа от рейки: шапка + лента сообщений + композер. */
export function StackyChatSkeleton() {
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col">
      <div className="flex h-12 shrink-0 items-center gap-2.5 border-b bg-card px-4">
        <Skeleton className="size-6.5 rounded-full" />
        <Skeleton className="h-4 w-20" />
      </div>
      <div className="flex-1 space-y-4 p-4">
        <Skeleton className="ml-auto h-10 w-2/3 max-w-sm rounded-lg" />
        <Skeleton className="h-16 w-3/4 max-w-md rounded-lg" />
        <Skeleton className="ml-auto h-10 w-1/2 max-w-sm rounded-lg" />
      </div>
      <Skeleton className="h-16 w-full shrink-0" />
    </div>
  );
}

/** Стартовый экран Stacky (/stacky): аватар, приветствие, поле ввода, подсказки. */
export function StackyStartSkeleton() {
  return (
    <div className="flex min-w-0 flex-1 flex-col items-center justify-center gap-8 px-4 py-10">
      <div className="flex flex-col items-center gap-5">
        <Skeleton className="size-24 rounded-full" />
        <Skeleton className="h-8 w-56" />
      </div>
      <div className="flex w-full max-w-2xl flex-col gap-4">
        <Skeleton className="h-32 w-full rounded-xl" />
        <div className="flex flex-wrap justify-center gap-2">
          <Skeleton className="h-8 w-44" />
          <Skeleton className="h-8 w-52" />
          <Skeleton className="h-8 w-40" />
        </div>
      </div>
    </div>
  );
}

/** Конструктор урока: заголовок, степпер из четырёх шагов, форма. */
export function ConstructorSkeleton() {
  return (
    <div className="flex min-h-0 flex-1 flex-col gap-4 p-5 md:p-8">
      <div className="space-y-2">
        <Skeleton className="h-3 w-32" />
        <Skeleton className="h-6 w-56" />
      </div>
      <div className="grid grid-cols-2 gap-1 rounded-md bg-muted p-[3px] md:h-10 md:grid-cols-4">
        {Array.from({ length: 4 }).map((_, i) => (
          <Skeleton key={i} className="h-8 w-full" />
        ))}
      </div>
      <Skeleton className="h-10 w-full max-w-xl" />
      <Skeleton className="h-64 w-full" />
    </div>
  );
}

/** Форма-страница — профиль. */
export function FormPageSkeleton({ fields = 4 }: { fields?: number }) {
  return (
    <PageContainer className="mx-auto max-w-3xl">
      <Skeleton className="mb-6 h-5 w-64" />
      <Card>
        <CardContent className="space-y-5 p-6">
          {Array.from({ length: fields }).map((_, i) => (
            <div key={i} className="space-y-2">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-9 w-full" />
            </div>
          ))}
          <Skeleton className="h-9 w-32" />
        </CardContent>
      </Card>
    </PageContainer>
  );
}

/** Настройки: слева список разделов, справа карточка раздела. */
export function SettingsSkeleton() {
  return (
    <PageContainer>
      <div className="flex flex-[1_0_auto] flex-col overflow-hidden rounded-md border border-t-2 border-t-brand bg-card md:min-h-0 md:flex-1 md:flex-row md:items-stretch">
        <div className="flex gap-1 border-b p-2 md:w-56 md:flex-col md:border-b-0 md:border-r">
          {Array.from({ length: 4 }).map((_, i) => (
            <Skeleton key={i} className="h-10 w-28 md:w-full" />
          ))}
        </div>
        <div className="min-w-0 flex-1 space-y-5 p-6 md:overflow-y-auto">
          <div className="space-y-2">
            <Skeleton className="h-3 w-20" />
            <Skeleton className="h-6 w-40" />
            <Skeleton className="h-4 w-64 max-w-full" />
          </div>
          <Skeleton className="h-20 w-full" />
          {Array.from({ length: 3 }).map((_, i) => (
            <div key={i} className="space-y-2">
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-9 w-full" />
            </div>
          ))}
        </div>
      </div>
    </PageContainer>
  );
}

/**
 * Страница задачи (full-bleed, без прокрутки страницы): слева шапка панели,
 * вкладки, условие и закреплённый подвал; справа шапка редактора, редактор
 * и свёрнутая шторка тестов. Ниже lg — переключатель вида и одна колонка.
 */
export function TaskPageSkeleton() {
  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-hidden">
      <div className="flex shrink-0 gap-2 border-b bg-card px-3 py-2 lg:hidden">
        <Skeleton className="h-8 flex-1" />
        <Skeleton className="h-8 flex-1" />
        <Skeleton className="h-8 flex-1" />
      </div>
      <div className="flex min-h-0 flex-1">
        <div className="flex min-h-0 w-full flex-col bg-card lg:w-[42%] lg:flex-none lg:border-r">
          <div className="flex h-10 shrink-0 items-center border-b px-3">
            <Skeleton className="h-3.5 w-24" />
          </div>
          <div className="flex h-9 shrink-0 items-center gap-4 border-b px-3">
            <Skeleton className="h-3.5 w-20" />
            <Skeleton className="h-3.5 w-20" />
            <Skeleton className="h-3.5 w-20" />
          </div>
          <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden p-5">
            <Skeleton className="h-5 w-32" />
            <Skeleton className="h-6 w-64" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-5/6" />
            <Skeleton className="h-4 w-4/6" />
            <Skeleton className="h-28 w-full" />
          </div>
          <div className="flex h-11 shrink-0 items-center justify-between border-t px-3">
            <Skeleton className="h-6 w-20" />
            <Skeleton className="h-6 w-32" />
          </div>
        </div>
        <div className="hidden min-h-0 flex-1 flex-col lg:flex">
          <div className="flex h-10 shrink-0 items-center justify-between border-b bg-card px-3">
            <Skeleton className="h-7 w-36" />
            <Skeleton className="h-6 w-24" />
          </div>
          <div className="min-h-0 flex-1">
            <EditorSkeleton />
          </div>
          <div className="flex h-10 shrink-0 items-center gap-2 border-t bg-card px-3">
            <Skeleton className="h-5 w-24" />
            <Skeleton className="h-5 w-32" />
          </div>
        </div>
      </div>
    </div>
  );
}

/** Конструктор аватара: карточка предпросмотра и сетка плиток вариантов. */
export function AvatarBuilderSkeleton() {
  return (
    <PageContainer className="mx-auto max-w-5xl">
      <Skeleton className="mb-4 h-8 w-24" />
      <Skeleton className="mb-6 h-4 w-96 max-w-full" />
      <div className="flex flex-col gap-6 lg:flex-row lg:items-start">
        <div className="flex flex-col items-center gap-5 rounded-lg border bg-surface p-5 lg:w-[260px] lg:shrink-0">
          <Skeleton className="size-32" />
          <div className="flex items-end gap-5">
            <Skeleton className="size-16" />
            <Skeleton className="size-8" />
          </div>
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
        </div>
        <div className="min-w-0 flex-1">
          <Skeleton className="h-9 w-80 max-w-full" />
          <div className="mt-4 grid grid-cols-3 gap-3 sm:grid-cols-4 xl:grid-cols-5">
            {Array.from({ length: 8 }).map((_, i) => (
              <Skeleton key={i} className="h-[110px] w-full" />
            ))}
          </div>
        </div>
      </div>
    </PageContainer>
  );
}

/** Профиль пользователя: общая шапка с именем и сводкой, календарь. */
export function UserProfileSkeleton() {
  return (
    <PageContainer>
      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[280px_minmax(0,1fr)]">
        <div className="space-y-4">
          <Skeleton className="size-24" />
          <div className="space-y-2">
            <Skeleton className="h-6 w-40" />
            <Skeleton className="h-4 w-28" />
          </div>
          <Skeleton className="h-9 w-full" />
          <div className="space-y-2">
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-4/5" />
          </div>
          <div className="space-y-2.5 border-t pt-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <div key={i} className="flex justify-between">
                <Skeleton className="h-4 w-24" />
                <Skeleton className="h-4 w-10" />
              </div>
            ))}
          </div>
        </div>
        <div className="flex flex-col gap-6">
          <Card>
            <CardContent className="space-y-4 p-5">
              <Skeleton className="h-3 w-32" />
              <Skeleton className="h-[110px] w-full" />
            </CardContent>
          </Card>
          <Card>
            <CardContent className="space-y-3 p-5">
              <Skeleton className="h-3 w-24" />
              <Skeleton className="h-16 w-full" />
            </CardContent>
          </Card>
        </div>
      </div>
    </PageContainer>
  );
}

/** Шапка содержимого вкладки — общая у журнала и аналитики. */
function GroupSectionHeadSkeleton() {
  return (
    <>
      <Skeleton className="h-7 w-48" />
      <Skeleton className="mt-2 mb-6 h-4 w-80 max-w-full" />
    </>
  );
}

/** Журнал потока: таблица «студент × задача». */
export function JournalSkeleton() {
  return (
    <>
      <GroupSectionHeadSkeleton />
      <div className="divide-y rounded-xl border bg-card">
        {Array.from({ length: 8 }).map((_, i) => (
          <div key={i} className="flex items-center gap-3 px-4 py-3">
            <Skeleton className="h-4 w-44 shrink-0" />
            <div className="flex flex-1 gap-3 overflow-hidden">
              {Array.from({ length: 14 }).map((_, k) => (
                <Skeleton key={k} className="size-4 shrink-0" />
              ))}
            </div>
          </div>
        ))}
      </div>
    </>
  );
}

/** Аналитика потока: «где застревают», воронка уроков, таблица задач. */
export function AnalyticsSkeleton() {
  return (
    <>
      <GroupSectionHeadSkeleton />
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
        {Array.from({ length: 2 }).map((_, i) => (
          <Card key={i}>
            <CardContent className="space-y-3 p-5">
              <Skeleton className="h-3 w-32" />
              {Array.from({ length: 4 }).map((_, k) => (
                <Skeleton key={k} className="h-5 w-full" />
              ))}
            </CardContent>
          </Card>
        ))}
      </div>
      <div className="mt-4">
        <ListRowsSkeleton rows={6} />
      </div>
    </>
  );
}
