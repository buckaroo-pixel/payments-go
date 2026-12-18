"use client";

import { useActionState, useState } from "react";
import { ArrowRight } from "lucide-react";
import { CodeEditor } from "@/shared/ui/CodeEditor";
import type { Task } from "@/entities/task/model/types";
import { codeTemplate, judge0LanguageToMonaco, type Language } from "@/entities/task/model/judge0-languages";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";
import type { Submission } from "@/entities/submission";
import { submitCode } from "@/features/submit-code/api/submit-code";
import { triggerCheck } from "@/features/trigger-check/api/trigger-check";
import { submitManual } from "@/features/submit-manual/api/submit-manual";
import { SandboxTerminal } from "@/widgets/terminal";
import { Button } from "@/shared/ui/button";
import { TestResultsPanel } from "./TestResultsPanel";

type SubmitState = { submission?: Submission; error?: string };

// Рабочая область дуэли (widgets/duel-room): редактор или терминал, тесты и
// один ember «Отправить решение». Язык выбирается из белого списка сервера,
// как на странице задачи (languages — GET /tasks/{id}/languages, язык задачи
// первым). Урок и страница задачи живут на widgets/task-workspace.
export function CodeJudgeWork({
  task,
  languages,
  initialSubmission,
  extraActions,
}: {
  task: Task;
  languages: Language[];
  initialSubmission: Submission | null;
  extraActions?: React.ReactNode;
}) {
  // Язык по умолчанию — язык последней попытки, если он допустим, иначе язык задачи.
  const allowed = new Set(languages.map((l) => l.id));
  const taskLang = languages[0]?.id ?? task.language_id!;
  const lastLang = initialSubmission?.code != null ? (initialSubmission.language_id ?? task.language_id ?? null) : null;
  const [lang, setLang] = useState(lastLang != null && allowed.has(lastLang) ? lastLang : taskLang);
  // Код по языкам: переключение не теряет набранное.
  const [drafts, setDrafts] = useState<Record<number, string>>({});
  const code = drafts[lang] ?? (lastLang === lang ? initialSubmission?.code : undefined) ?? codeTemplate(lang);
  const action = submitCode.bind(null, task.id);
  const [state, formAction, pending] = useActionState<SubmitState, FormData>(action, { submission: initialSubmission ?? undefined });
  const submission = state.submission ?? initialSubmission;

  return (
    <form action={formAction} className="flex min-h-0 flex-1 flex-col gap-3">
      <input type="hidden" name="code" value={code} />
      <input type="hidden" name="language_id" value={lang} />
      <Select value={String(lang)} onValueChange={(v) => setLang(Number(v))} disabled={languages.length < 2}>
        <SelectTrigger size="sm" aria-label="Язык решения" className="w-fit min-w-0 font-mono text-[12px]">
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
      <CodeEditor
        value={code}
        onChange={(v) => setDrafts((d) => ({ ...d, [lang]: v }))}
        language={judge0LanguageToMonaco(lang)}
        className="min-h-[180px] flex-1 rounded-md border"
      />
      <TestResultsPanel submission={submission ?? null} pending={pending} />
      {state.error && <p className="text-[13px] text-destructive">{state.error}</p>}
      <div className="flex flex-wrap gap-2">
        {/* "Запустить тесты" — прогон без зачёта (см. Волна 2, Блок 4):
            тот же submitCode, но с dry_run=true — вторая submit-кнопка той
            же формы, её name/value попадают в formData только когда сабмит
            вызвала она (нативное поведение форм с несколькими submit). */}
        <Button type="submit" name="dry_run" value="true" variant="outline" disabled={pending} className="h-11">
          Запустить тесты
        </Button>
        <Button type="submit" disabled={pending} className="h-11 min-w-[160px] flex-1 gap-2">
          {pending ? "Отправляем…" : "Отправить решение"}
          {!pending && <ArrowRight className="size-4" />}
        </Button>
        {extraActions}
      </div>
    </form>
  );
}

export function SshSandboxWork({ task, initialSubmission, extraActions }: { task: Task; initialSubmission: Submission | null; extraActions?: React.ReactNode }) {
  const isManual = task.check_mode === "manual";
  const action = (isManual ? submitManual : triggerCheck).bind(null, task.id);
  const [state, formAction, pending] = useActionState<SubmitState, FormData>(action, { submission: initialSubmission ?? undefined });
  const submission = state.submission ?? initialSubmission;

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3">
      <div className="min-h-[180px] flex-1 overflow-hidden rounded-md border">
        <SandboxTerminal taskId={task.id} />
      </div>
      {/* status=manual_review показывает время отправки вместо списка тестов
          (см. TestResultsPanel) — форма ниже всё равно активна, повторная
          отправка доступна (см. CLAUDE.md, "Шаг 3"). */}
      <TestResultsPanel submission={submission ?? null} pending={pending} />
      {state.error && <p className="text-[13px] text-destructive">{state.error}</p>}
      <form action={formAction} className="flex flex-wrap gap-2">
        {/* dry-run только для автопроверки — ручная и так не даёт мгновенного
            вердикта, "пробный запуск" ей нечего показать (см. Волна 2, Блок 4). */}
        {!isManual && (
          <Button type="submit" name="dry_run" value="true" variant="outline" disabled={pending} className="h-11">
            Запустить тесты
          </Button>
        )}
        <Button type="submit" disabled={pending} className="h-11 min-w-[160px] flex-1 gap-2">
          {pending ? "Отправляем…" : "Отправить решение"}
          {!pending && <ArrowRight className="size-4" />}
        </Button>
        {extraActions}
      </form>
    </div>
  );
}
