"use client";

import { useRef, useState, useTransition } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import {
  ArrowLeft,
  ChevronDown,
  ChevronUp,
  History,
  Maximize2,
  MessageSquare,
  Minimize2,
  PanelLeftClose,
  PanelLeftOpen,
  PanelRightClose,
  PanelRightOpen,
  Play,
  RotateCcw,
  Send,
} from "lucide-react";
import { toast } from "sonner";
import type { CommentList, CommentReply, CommentSort } from "@/entities/comment";
import { appendCommentPage, patchComment } from "@/entities/comment/model/types";
import type { Submission } from "@/entities/submission";
import type { Language, SimilarTask, Task, TestCase } from "@/entities/task";
import { codeTemplate, judge0LanguageToMonaco } from "@/entities/task/model/judge0-languages";
import { difficultyLabel, tierLabel } from "@/entities/task/model/types";
import { TaskExamples } from "@/entities/task/ui/TaskExamples";
import { submitCode } from "@/features/submit-code/api/submit-code";
import { triggerCheck } from "@/features/trigger-check/api/trigger-check";
import { submitManual } from "@/features/submit-manual/api/submit-manual";
import { TaskReactions } from "@/features/rate-task";
import { loadComments } from "@/features/sort-comments";
import { TestResultsPanel } from "@/widgets/task-work";
import { TaskComments } from "@/widgets/task-comments";
import { cn } from "cn";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/shared/ui/accordion";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { CodeEditor } from "@/shared/ui/CodeEditor";
import { EditorSkeleton } from "@/shared/ui/EditorSkeleton";
import { Markdown } from "@/shared/ui/Markdown";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@/shared/ui/toggle-group";
import { readDraft, readLanguage, writeDraft, writeLanguage } from "../model/storage";
import { useIsClient } from "../model/use-is-client";
import { AttemptsTab } from "./AttemptsTab";
import { IconAction } from "./IconAction";
import { SandboxPane } from "./SandboxPane";
import { SimilarList } from "./SimilarList";
import { SolutionsTab } from "./SolutionsTab";
import { TestCasesList } from "./TestCasesList";

type Block = "left" | "right" | "drawer";
type LeftTab = "description" | "theory" | "solutions" | "attempts";
type MobileView = "description" | "work" | "tests";
type DrawerTab = "cases" | "results";
type ActionResult = { submission?: Submission; error?: string };

export interface TaskWorkspaceProps {
  task: Task;
  testCases: TestCase[];
  languages: Language[];
  latestSubmission: Submission | null;
  attempts: Submission[];
  attemptsTotal: number;
  comments: CommentList;
  // passedSubmissions — свои зачтённые сабмиты: чем подкрепить комментарий.
  passedSubmissions: Submission[];
  // similar — «Похожие» под описанием; нет (шаг «Задача» урока) — нет ни
  // «Похожих», ни «Тегов»: урок ведёт по курсу, а не в каталог.
  similar?: SimilarTask[];
  currentUserId: number;
  staff: boolean;
  // backLink — «← Миссии/К курсу» в шапке левой панели (у урока — «К курсу»,
  // оглавление при этом остаётся в полосе урока).
  backLink?: { href: string; label: string };
  submissionsHref: string;
  // theory — теория урока: вкладка-справка «Теория» рядом с описанием.
  theory?: string;
  // fixedLanguage — решение всегда на языке задачи (урок): выбора языка
  // нет, language_id не отправляется (сервер берёт язык задачи).
  fixedLanguage?: boolean;
}

/**
 * Страница задачи в духе LeetCode. Страница целиком не прокручивается —
 * прокручивается содержимое блоков:
 *  - слева — вкладки «Описание / Решения / Попытки» (у урока ещё «Теория»
 *    после описания); под описанием — раскрывающиеся «Теги», «Похожие»
 *    (у урока их нет), «Дискуссия»; внизу панели —
 *    закреплённый подвал с оценкой задачи и кнопкой «Дискуссия · N»;
 *  - справа — редактор (выбор языка — кроме урока, где язык всегда язык
 *    задачи; «восстановить», «сбросить», во весь экран) или терминал
 *    песочницы;
 *  - под правой панелью — шторка «Тест-кейсы / Результат тестов»,
 *    свёрнутая по умолчанию, раскрывается вверх поверх редактора и сама
 *    открывается на результатах после запуска/отправки.
 * Любой блок разворачивается на всю рабочую область и сворачивается (левый
 * и правый — в узкую полосу с кнопкой возврата), разделитель между
 * панелями перетаскивается. Ниже lg — одна колонка с переключателем
 * «Описание / Код / Тесты».
 *
 * Действия «Запустить» (пробный прогон по тестам, не засчитывается) и
 * «Отправить» (единственный ember-CTA экрана) — в полосе шторки тестов,
 * слева от «Развернуть». Правила (язык, зачёт, видимость решений) держит
 * сервер.
 */
export function TaskWorkspace(props: TaskWorkspaceProps) {
  const { task, testCases, languages, latestSubmission, passedSubmissions, similar, currentUserId, staff, theory, fixedLanguage } = props;
  const router = useRouter();
  const isClient = useIsClient();
  const isCode = task.language_id !== undefined;
  const isManual = task.check_mode === "manual";
  const languageNames = Object.fromEntries(languages.map((l) => [l.id, l.name])) as Record<number, string>;

  // ── раскладка ──────────────────────────────────────────────────────────
  const [maximized, setMaximized] = useState<Block | null>(null);
  const [leftCollapsed, setLeftCollapsed] = useState(false);
  const [rightCollapsed, setRightCollapsed] = useState(false);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerTab, setDrawerTab] = useState<DrawerTab>(isCode ? "cases" : "results");
  const [mobileView, setMobileView] = useState<MobileView>("description");
  const [leftPct, setLeftPct] = useState(42);
  const areaRef = useRef<HTMLDivElement>(null);

  function toggleMaximize(block: Block) {
    setMaximized((m) => (m === block ? null : block));
  }
  function collapseLeft() {
    setMaximized(null);
    setLeftCollapsed(true);
    setRightCollapsed(false);
  }
  function collapseRight() {
    setMaximized(null);
    setRightCollapsed(true);
    setLeftCollapsed(false);
  }

  // Перетаскивание разделителя: ширина левой панели в процентах области,
  // в пределах, где обе панели ещё читаются.
  function startResize(e: React.PointerEvent<HTMLDivElement>) {
    const area = areaRef.current;
    if (!area) return;
    e.preventDefault();
    const rect = area.getBoundingClientRect();
    const move = (ev: PointerEvent) => {
      const pct = ((ev.clientX - rect.left) / rect.width) * 100;
      setLeftPct(Math.min(70, Math.max(25, pct)));
    };
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  }

  // ── левая панель ───────────────────────────────────────────────────────
  const [leftTab, setLeftTab] = useState<LeftTab>("description");
  const [openSections, setOpenSections] = useState<string[]>([]);
  const discussionRef = useRef<HTMLDivElement>(null);
  // Обсуждение приходит страницами веток (из них же вкладка «Решения» и
  // счётчик «Дискуссия · N» — он по всему обсуждению, от сервера).
  const [comments, setComments] = useState<CommentList>(props.comments);
  // Порядок обсуждения — серверный: смена перечитывает первую страницу
  // (loadComments), «Показать ещё» дописывает следующую в том же порядке.
  const [commentSort, setCommentSort] = useState<CommentSort>("best");
  const [sortingComments, startSortingComments] = useTransition();
  const [loadingMoreComments, startLoadingMoreComments] = useTransition();
  // Поколение списка: страница, запрошенная до смены сортировки или
  // перечитывания страницы, в новый список не дописывается.
  const commentsGen = useRef(0);
  function changeCommentSort(next: CommentSort) {
    setCommentSort(next);
    const gen = ++commentsGen.current;
    startSortingComments(async () => {
      try {
        const list = await loadComments(task.id, next);
        if (gen === commentsGen.current) setComments(list);
      } catch {
        toast.error("Не удалось отсортировать обсуждение — попробуйте ещё раз");
      }
    });
  }
  function loadMoreComments() {
    const cursor = comments.next_cursor;
    if (!cursor) return;
    const gen = commentsGen.current;
    startLoadingMoreComments(async () => {
      try {
        const page = await loadComments(task.id, commentSort, cursor);
        if (gen !== commentsGen.current) return;
        // Снимок порядка истёк — сервер прислал свежую первую страницу.
        if (page.reset) setComments(page);
        else setComments((prev) => appendCommentPage(prev, page));
      } catch {
        toast.error("Не удалось загрузить комментарии — попробуйте ещё раз");
      }
    });
  }
  const [attempts, setAttempts] = useState<Submission[]>(props.attempts);
  const [selectedAttempt, setSelectedAttempt] = useState<number | null>(null);

  // Серверные данные обновились (router.refresh после зачёта: открылись
  // решения, пополнились попытки) — берём их поверх локальных правок.
  const [seenComments, setSeenComments] = useState(props.comments);
  if (props.comments !== seenComments) {
    setSeenComments(props.comments);
    setComments(props.comments);
    // Страница перечитала обсуждение в порядке по умолчанию.
    setCommentSort("best");
  }
  const [seenAttempts, setSeenAttempts] = useState(props.attempts);
  if (props.attempts !== seenAttempts) {
    setSeenAttempts(props.attempts);
    setAttempts(props.attempts);
  }

  function patchLoadedComment(id: number, fields: Partial<CommentReply>) {
    setComments((prev) => patchComment(prev, id, fields));
  }

  function openDiscussion() {
    setLeftTab("description");
    setOpenSections((s) => (s.includes("discussion") ? s : [...s, "discussion"]));
    setMobileView("description");
    setLeftCollapsed(false);
    setMaximized((m) => (m === "left" ? m : null));
    // Раскрывающийся блок растёт 200 мс; прокрутка раньше упёрлась бы в старую
    // высоту панели, поэтому из закрытого состояния ждём конца анимации.
    const wasOpen = openSections.includes("discussion");
    window.setTimeout(() => discussionRef.current?.scrollIntoView({ block: "start", behavior: "smooth" }), wasOpen ? 0 : 220);
  }

  // ── редактор ───────────────────────────────────────────────────────────
  // Язык и код до гидратации — по умолчанию (сервер не знает черновиков),
  // после — из localStorage (useIsClient), без эффекта и без расхождения
  // разметки. Черновик — на пару (задача, язык).
  // С fixedLanguage допустим только язык задачи: попытки на других языках
  // (сделанные на странице задачи) в редактор урока не восстанавливаются.
  const allowed = new Set(fixedLanguage ? [task.language_id ?? 0] : languages.map((l) => l.id));
  const pick = (id: number | null | undefined) => (id != null && allowed.has(id) ? id : null);
  const latestCodeLang = latestSubmission?.code != null ? (latestSubmission.language_id ?? task.language_id ?? null) : null;
  const defaultLang = fixedLanguage ? (task.language_id ?? 0) : (languages[0]?.id ?? task.language_id ?? 0);
  const [langOverride, setLangOverride] = useState<number | null>(null);
  const [drafts, setDrafts] = useState<Record<number, string>>({});
  const lang = fixedLanguage
    ? defaultLang
    : (langOverride ?? (isClient ? pick(readLanguage(currentUserId, task.id)) : null) ?? pick(latestCodeLang) ?? defaultLang);
  const code =
    drafts[lang] ??
    (isClient ? readDraft(currentUserId, task.id, lang) : null) ??
    (latestCodeLang === lang ? latestSubmission?.code : undefined) ??
    codeTemplate(lang);

  function setCodeFor(languageId: number, value: string) {
    setDrafts((d) => ({ ...d, [languageId]: value }));
    writeDraft(currentUserId, task.id, languageId, value);
  }
  function changeLanguage(id: number) {
    setLangOverride(id);
    writeLanguage(currentUserId, task.id, id);
  }
  function resetCode() {
    const prev = code;
    const forLang = lang;
    setCodeFor(forLang, codeTemplate(forLang));
    toast("Код сброшен к заготовке", { action: { label: "Вернуть", onClick: () => setCodeFor(forLang, prev) } });
  }
  // Восстановить можно код попытки на допустимом языке.
  function canRestore(s: Submission) {
    return isCode && s.code != null && pick(s.language_id ?? task.language_id) != null;
  }
  function restoreFrom(s: Submission) {
    if (s.code == null || !canRestore(s)) return;
    const l = pick(s.language_id ?? task.language_id) ?? lang;
    if (!fixedLanguage) changeLanguage(l);
    setCodeFor(l, s.code);
    setMobileView("work");
    toast.success("Код попытки — в редакторе");
  }
  const lastWithCode = attempts.find(canRestore) ?? (latestSubmission && canRestore(latestSubmission) ? latestSubmission : undefined);

  // ── запуск / отправка ──────────────────────────────────────────────────
  const [submission, setSubmission] = useState<Submission | null>(latestSubmission);
  const [pending, startTransition] = useTransition();
  const [pendingKind, setPendingKind] = useState<"run" | "submit" | null>(null);

  function run(dryRun: boolean) {
    if (isCode && !code.trim()) {
      toast.error("код не может быть пустым");
      return;
    }
    const fd = new FormData();
    if (isCode) {
      fd.set("code", code);
      if (!fixedLanguage) fd.set("language_id", String(lang));
    }
    if (dryRun) fd.set("dry_run", "true");
    setPendingKind(dryRun ? "run" : "submit");
    setDrawerTab("results");
    setDrawerOpen(true);
    setMobileView("tests");
    startTransition(async () => {
      let res: ActionResult;
      if (isCode) res = await submitCode(task.id, {}, fd);
      else if (isManual) res = await submitManual(task.id, {});
      else res = await triggerCheck(task.id, {}, fd);
      setPendingKind(null);
      if (res.error || !res.submission) {
        toast.error(res.error ?? "не удалось выполнить");
        return;
      }
      const sub = res.submission;
      setSubmission(sub);
      setAttempts((prev) => [sub, ...prev.filter((a) => a.id !== sub.id)]);
      if (!sub.dry_run && sub.status === "passed") {
        toast.success("Задача зачтена");
        // Зачёт открывает решения других и комментарии — перечитываем
        // серверные данные страницы (черновики и раскладка остаются).
        router.refresh();
      }
    });
  }

  // ── производное для раскладки ─────────────────────────────────────────
  // Классы, не условный рендер: блоки не размонтируются (Monaco/xterm и
  // набранный текст живут), видимость ниже lg — по mobileView, с lg — по
  // maximized/collapsed.
  const leftDesktop = maximized ? maximized === "left" : !leftCollapsed;
  const rightDesktop = maximized ? maximized !== "left" : !rightCollapsed;
  const drawerFullDesktop = maximized === "drawer";
  const commentCount = comments.comment_count;
  const tier = tierLabel(task);
  // Теги — вместе с «Похожими»: у урока нет ни того, ни другого.
  const tags = similar ? (task.tags ?? []) : [];

  const layoutLeftActions = (
    <>
      <IconAction
        icon={maximized === "left" ? Minimize2 : Maximize2}
        label={maximized === "left" ? "Вернуть раскладку" : "Развернуть описание"}
        onClick={() => toggleMaximize("left")}
        className="hidden lg:inline-flex"
      />
      <IconAction icon={PanelLeftClose} label="Свернуть описание" onClick={collapseLeft} className="hidden lg:inline-flex" />
    </>
  );
  const layoutRightActions = (
    <>
      <IconAction
        icon={maximized === "right" ? Minimize2 : Maximize2}
        label={maximized === "right" ? "Вернуть раскладку" : "Во весь экран"}
        onClick={() => toggleMaximize("right")}
        className="hidden lg:inline-flex"
      />
      <IconAction icon={PanelRightClose} label="Свернуть панель" onClick={collapseRight} className="hidden lg:inline-flex" />
    </>
  );

  // «Запустить» и «Отправить» — в полосе шторки тестов, слева от
  // «Развернуть»: рядом с результатом, который они открывают.
  const runActions = (
    <>
      {isCode || !isManual ? (
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => run(true)}
          disabled={pending}
          aria-label={pendingKind === "run" ? "Запускаем…" : "Запустить"}
          title="Запустить"
          className="gap-1.5"
        >
          <Play className="size-3.5" />
          <span className="hidden sm:inline">{pendingKind === "run" ? "Запускаем…" : "Запустить"}</span>
        </Button>
      ) : null}
      <Button type="button" size="sm" onClick={() => run(false)} disabled={pending} className="gap-1.5">
        <Send className="size-3.5" />
        {pendingKind === "submit"
          ? isCode
            ? "Отправляем…"
            : "Проверяем…"
          : isCode
            ? "Отправить"
            : isManual
              ? "На проверку"
              : "Проверить"}
      </Button>
    </>
  );

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">

      {/* Ниже lg — одна колонка и переключатель вида. */}
      <div className="flex shrink-0 border-b bg-card px-3 py-2 lg:hidden">
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={mobileView}
          onValueChange={(v) => v && setMobileView(v as MobileView)}
          className="w-full"
        >
          <ToggleGroupItem value="description" className="flex-1 font-mono text-[12px]">
            Описание
          </ToggleGroupItem>
          <ToggleGroupItem value="work" className="flex-1 font-mono text-[12px]">
            {isCode ? "Код" : "Терминал"}
          </ToggleGroupItem>
          <ToggleGroupItem value="tests" className="flex-1 font-mono text-[12px]">
            {isCode ? "Тесты" : "Проверка"}
          </ToggleGroupItem>
        </ToggleGroup>
      </div>

      <div
        ref={areaRef}
        className="flex min-h-0 min-w-0 flex-1 overflow-hidden"
        style={{ "--left-w": `${leftPct}%` } as React.CSSProperties}
      >
        {/* Свёрнутая левая панель — узкая полоса с возвратом. */}
        {!maximized && leftCollapsed && (
          <Rail side="left" label="Описание" onRestore={() => setLeftCollapsed(false)} />
        )}

        {/* ── левая панель ── */}
        <section
          aria-label="Описание задачи"
          className={cn(
            "min-h-0 min-w-0 flex-col bg-card",
            mobileView === "description" ? "flex w-full" : "hidden",
            leftDesktop ? "lg:flex" : "lg:hidden",
            leftDesktop && rightDesktop ? "lg:w-(--left-w) lg:flex-none" : "lg:w-auto lg:flex-1",
          )}
        >
          {/* Без ссылок (урок, студент) в шапке остаются только действия
              раскладки — они есть лишь с lg, ниже шапку не рисуем. */}
          <div className={cn("h-10 shrink-0 items-center gap-3 border-b px-3", props.backLink || staff ? "flex" : "hidden lg:flex")}>
            {props.backLink && (
              <Link href={props.backLink.href} className="flex items-center gap-1.5 font-mono text-[12px] text-muted-foreground hover:text-foreground">
                <ArrowLeft className="size-3.5" />
                {props.backLink.label}
              </Link>
            )}
            {staff && (
              <Link href={props.submissionsHref} className="truncate font-mono text-[12px] text-brand hover:underline">
                сабмиты студентов →
              </Link>
            )}
            <div className="ml-auto flex items-center gap-0.5">{layoutLeftActions}</div>
          </div>

          <Tabs value={leftTab} onValueChange={(v) => setLeftTab(v as LeftTab)} className="min-h-0 flex-1 gap-0">
            <TabsList variant="line" aria-label="Задача" className="w-full shrink-0 justify-start rounded-none border-b px-3">
              <TabsTrigger value="description" className="flex-none font-mono text-[12.5px]">
                Описание
              </TabsTrigger>
              {theory != null && (
                <TabsTrigger value="theory" className="flex-none font-mono text-[12.5px]">
                  Теория
                </TabsTrigger>
              )}
              {isCode && (
                <TabsTrigger value="solutions" className="flex-none font-mono text-[12.5px]">
                  Решения
                </TabsTrigger>
              )}
              <TabsTrigger value="attempts" className="flex-none font-mono text-[12.5px]">
                Попытки
              </TabsTrigger>
            </TabsList>

            <TabsContent
              value="description"
              forceMount
              className={cn("min-h-0 min-w-0 overflow-y-auto", leftTab === "description" ? "block" : "hidden")}
            >
              <div className="px-5 pt-5 pb-6">
                <div className="flex flex-wrap items-center gap-2">
                  {tier && (
                    <Badge variant="outline" className={cn("font-mono text-[11px] font-normal", task.dan_tier != null && "border-brand text-brand")}>
                      {tier}
                    </Badge>
                  )}
                  <Badge variant="outline" className="font-mono text-[11px] font-normal">
                    {difficultyLabel[task.difficulty]}
                  </Badge>
                  {!isCode && (
                    <span className="font-mono text-[11px] text-muted-foreground">
                      {isManual ? "проверяет преподаватель" : "проверка автоматическая"}
                    </span>
                  )}
                </div>
                <h2 className="mt-3 font-mono text-[19px] font-bold tracking-tight">{task.title}</h2>
                <Markdown size="sm" className="mt-4">
                  {task.description}
                </Markdown>
                <TaskExamples testCases={testCases} />
              </div>

              <Accordion type="multiple" value={openSections} onValueChange={setOpenSections} className="border-t px-5">
                {tags.length > 0 && (
                  <AccordionItem value="tags">
                    <AccordionTrigger className="font-mono text-[13px] font-bold hover:no-underline">Теги</AccordionTrigger>
                    <AccordionContent className="flex flex-wrap gap-2">
                      {tags.map((t) => (
                        <Badge key={t} variant="outline" className="font-mono text-[11.5px] font-normal">
                          #{t}
                        </Badge>
                      ))}
                    </AccordionContent>
                  </AccordionItem>
                )}
                {similar && similar.length > 0 && (
                  <AccordionItem value="similar">
                    <AccordionTrigger className="font-mono text-[13px] font-bold hover:no-underline">Похожие</AccordionTrigger>
                    <AccordionContent>
                      <SimilarList tasks={similar} />
                    </AccordionContent>
                  </AccordionItem>
                )}
                <AccordionItem value="discussion" ref={discussionRef} className="scroll-mt-2">
                  <AccordionTrigger className="font-mono text-[13px] font-bold hover:no-underline">
                    Дискуссия · {commentCount}
                  </AccordionTrigger>
                  <AccordionContent>
                    <TaskComments
                      taskId={task.id}
                      comments={comments}
                      onCommentsChange={setComments}
                      onLoadMore={loadMoreComments}
                      loadingMore={loadingMoreComments}
                      canSeeSolutions={comments.can_see_solutions}
                      passedSubmissions={passedSubmissions}
                      currentUserId={currentUserId}
                      canModerate={staff}
                      languageNames={languageNames}
                      sort={commentSort}
                      onSortChange={changeCommentSort}
                      sorting={sortingComments}
                    />
                  </AccordionContent>
                </AccordionItem>
              </Accordion>
            </TabsContent>

            {theory != null && (
              <TabsContent
                value="theory"
                forceMount
                className={cn("min-h-0 min-w-0 overflow-y-auto", leftTab === "theory" ? "block" : "hidden")}
              >
                <Markdown size="sm" className="px-5 pt-5 pb-6">
                  {theory}
                </Markdown>
              </TabsContent>
            )}

            {isCode && (
              <TabsContent
                value="solutions"
                forceMount
                className={cn("min-h-0 min-w-0 overflow-y-auto", leftTab === "solutions" ? "block" : "hidden")}
              >
                <SolutionsTab
                  threads={comments.threads}
                  hasMore={comments.next_cursor != null}
                  onLoadMore={loadMoreComments}
                  loadingMore={loadingMoreComments || sortingComments}
                  canSeeSolutions={comments.can_see_solutions}
                  currentUserId={currentUserId}
                  languageNames={languageNames}
                  canShare={passedSubmissions.length > 0}
                  onShare={openDiscussion}
                  onPatch={patchLoadedComment}
                />
              </TabsContent>
            )}

            <TabsContent
              value="attempts"
              forceMount
              className={cn("min-h-0 min-w-0 overflow-y-auto", leftTab === "attempts" ? "block" : "hidden")}
            >
              <AttemptsTab
                attempts={attempts}
                total={Math.max(props.attemptsTotal, attempts.length)}
                selectedId={selectedAttempt}
                onSelect={setSelectedAttempt}
                onRestore={restoreFrom}
                languageNames={languageNames}
                canRestore={canRestore}
              />
            </TabsContent>
          </Tabs>

          {/* Подвал левой панели — закреплён: оценка задачи и путь в дискуссию. */}
          <div className="flex h-11 shrink-0 items-center gap-2 border-t px-3">
            {task.reaction && <TaskReactions taskId={task.id} initial={task.reaction} />}
            <Button type="button" variant="ghost" size="sm" onClick={openDiscussion} className="ml-auto gap-1.5 font-mono text-[12px] text-muted-foreground">
              <MessageSquare className="size-3.5" />
              Дискуссия · {commentCount}
            </Button>
          </div>
        </section>

        {/* Разделитель — только когда видны обе панели. */}
        {leftDesktop && rightDesktop && (
          <div
            role="separator"
            aria-orientation="vertical"
            aria-label="Ширина панелей"
            onPointerDown={startResize}
            className="relative hidden w-px shrink-0 cursor-col-resize bg-border after:absolute after:inset-y-0 after:-left-1 after:w-2 hover:bg-brand lg:block"
          />
        )}

        {/* ── правая панель ── */}
        <section
          aria-label={isCode ? "Решение" : "Песочница"}
          className={cn(
            "relative min-h-0 min-w-0 flex-1 flex-col",
            mobileView === "description" ? "hidden" : "flex",
            rightDesktop ? "lg:flex" : "lg:hidden",
          )}
        >
          {isCode ? (
            <>
              <div className="flex h-10 shrink-0 items-center gap-2 border-b bg-card px-3">
                {fixedLanguage ? (
                  // Язык урока не выбирается — только подпись.
                  <span className="truncate font-mono text-[12px] text-muted-foreground">{languageNames[lang] ?? "Решение"}</span>
                ) : (
                  <Select value={String(lang)} onValueChange={(v) => changeLanguage(Number(v))} disabled={!isClient || languages.length < 2}>
                    <SelectTrigger size="sm" aria-label="Язык решения" className="min-w-0 font-mono text-[12px]">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent align="start">
                      {languages.map((l) => (
                        <SelectItem key={l.id} value={String(l.id)} className="font-mono text-[12px]">
                          {l.name}
                          {l.default ? " · язык задачи" : ""}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
                <div className="ml-auto flex items-center gap-0.5">
                  <IconAction
                    icon={History}
                    label="Код последней попытки"
                    onClick={() => lastWithCode && restoreFrom(lastWithCode)}
                    disabled={!lastWithCode || !isClient}
                  />
                  <IconAction icon={RotateCcw} label="Сбросить к заготовке" onClick={resetCode} disabled={!isClient} />
                  {layoutRightActions}
                </div>
              </div>
              <div className="relative min-h-0 flex-1 pb-11">
                {isClient ? (
                  <CodeEditor
                    value={code}
                    onChange={(v) => setCodeFor(lang, v)}
                    language={judge0LanguageToMonaco(lang)}
                    className="h-full"
                  />
                ) : (
                  <EditorSkeleton />
                )}
                <Drawer
                  isCode={isCode}
                  tab={drawerTab}
                  onTab={setDrawerTab}
                  open={drawerOpen}
                  onOpenChange={setDrawerOpen}
                  fullMobile={mobileView === "tests"}
                  fullDesktop={drawerFullDesktop}
                  onMaximize={() => toggleMaximize("drawer")}
                  actions={runActions}
                  testCases={testCases}
                  submission={submission}
                  pending={pending}
                />
              </div>
            </>
          ) : (
            <div className="relative flex min-h-0 flex-1 flex-col pb-11">
              <SandboxPane taskId={task.id} layoutActions={layoutRightActions} />
              <Drawer
                isCode={false}
                tab="results"
                onTab={setDrawerTab}
                open={drawerOpen}
                onOpenChange={setDrawerOpen}
                fullMobile={mobileView === "tests"}
                fullDesktop={drawerFullDesktop}
                onMaximize={() => toggleMaximize("drawer")}
                actions={runActions}
                testCases={[]}
                submission={submission}
                pending={pending}
              />
            </div>
          )}
        </section>

        {!maximized && rightCollapsed && (
          <Rail side="right" label={isCode ? "Код" : "Терминал"} onRestore={() => setRightCollapsed(false)} />
        )}
      </div>
    </div>
  );
}

/** Узкая полоса свёрнутой панели (только с lg). */
function Rail({ side, label, onRestore }: { side: "left" | "right"; label: string; onRestore: () => void }) {
  return (
    <div className={cn("hidden w-10 shrink-0 flex-col items-center gap-3 bg-card py-2 lg:flex", side === "left" ? "border-r" : "border-l")}>
      <IconAction icon={side === "left" ? PanelLeftOpen : PanelRightOpen} label={`Развернуть: ${label}`} onClick={onRestore} />
      <span className="font-mono text-[11px] text-muted-foreground [writing-mode:vertical-rl]">{label}</span>
    </div>
  );
}

/**
 * Шторка под правой панелью: свёрнута до полосы с вкладками, раскрывается
 * вверх поверх редактора (половина высоты) или на всю панель (развернуть;
 * ниже lg — вид «Тесты»).
 */
function Drawer({
  isCode,
  tab,
  onTab,
  open,
  onOpenChange,
  fullMobile,
  fullDesktop,
  onMaximize,
  actions,
  testCases,
  submission,
  pending,
}: {
  isCode: boolean;
  tab: DrawerTab;
  onTab: (t: DrawerTab) => void;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  fullMobile: boolean;
  fullDesktop: boolean;
  onMaximize: () => void;
  // Кнопки запуска и сдачи — в полосе, слева от «Развернуть».
  actions: React.ReactNode;
  testCases: TestCase[];
  submission: Submission | null;
  pending: boolean;
}) {
  const expandedDesktop = fullDesktop || open;
  const expandedMobile = fullMobile || open;
  const results = submission?.test_results ?? [];
  const passed = results.filter((r) => r.passed).length;

  function select(t: DrawerTab) {
    onTab(t);
    onOpenChange(true);
  }

  return (
    <div
      className={cn(
        "absolute inset-x-0 bottom-0 z-10 flex flex-col border-t bg-card",
        fullMobile ? "max-lg:top-0 max-lg:border-t-0" : open ? "max-lg:top-1/2" : "max-lg:h-11",
        fullDesktop ? "lg:top-0 lg:border-t-0" : open ? "lg:top-1/2" : "lg:h-11",
      )}
    >
      <div className="flex h-11 shrink-0 items-center gap-1 px-2">
        {isCode && (
          <DrawerTabButton active={tab === "cases"} onClick={() => select("cases")}>
            Тест-кейсы
          </DrawerTabButton>
        )}
        <DrawerTabButton active={tab === "results" || !isCode} onClick={() => select("results")}>
          {/* На узком экране в полосе ещё две кнопки — подпись короче. */}
          Результат<span className="hidden sm:inline">{isCode ? " тестов" : " проверки"}</span>
          {pending ? (
            <span className="size-1.5 animate-pulse rounded-full bg-state" aria-hidden="true" />
          ) : results.length > 1 ? (
            <span className={cn("font-mono text-[11px]", passed === results.length ? "text-success" : "text-destructive")}>
              {passed}/{results.length}
            </span>
          ) : null}
        </DrawerTabButton>
        <div className="ml-auto flex items-center gap-0.5">
          <div className="mr-1.5 flex items-center gap-1.5">{actions}</div>
          <IconAction
            icon={fullDesktop ? Minimize2 : Maximize2}
            label={fullDesktop ? "Вернуть раскладку" : "Развернуть тесты"}
            onClick={onMaximize}
            className="hidden lg:inline-flex"
          />
          {!fullDesktop && (
            <IconAction
              icon={open ? ChevronDown : ChevronUp}
              label={open ? "Свернуть" : "Раскрыть"}
              onClick={() => onOpenChange(!open)}
              className={cn(fullMobile && "max-lg:hidden")}
            />
          )}
        </div>
      </div>
      <div
        className={cn(
          "min-h-0 flex-1 overflow-y-auto border-t",
          expandedMobile ? "max-lg:block" : "max-lg:hidden",
          expandedDesktop ? "lg:block" : "lg:hidden",
        )}
      >
        {tab === "cases" && isCode ? (
          <TestCasesList testCases={testCases} />
        ) : submission || pending ? (
          <div className="p-4">
            <TestResultsPanel submission={submission} pending={pending} />
            {!pending && submission && (submission.test_results ?? []).length === 0 && submission.output && (
              <pre className="mt-3 overflow-x-auto whitespace-pre-wrap font-mono text-[12.5px] text-muted-foreground">{submission.output}</pre>
            )}
          </div>
        ) : (
          <p className="p-4 text-[13px] text-muted-foreground">
            {isCode
              ? "Нажмите «Запустить» — здесь появятся результаты по открытым тестам."
              : "Нажмите «Проверить», когда выполните задание в песочнице, — здесь появится результат."}
          </p>
        )}
      </div>
    </div>
  );
}

function DrawerTabButton({ active, onClick, children }: { active: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "flex h-7 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-md px-2 font-mono text-[12px] sm:px-2.5",
        active ? "bg-muted text-foreground" : "text-muted-foreground hover:text-foreground",
      )}
    >
      {children}
    </button>
  );
}
