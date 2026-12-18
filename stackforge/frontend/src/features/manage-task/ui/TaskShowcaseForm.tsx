"use client";

import { useState, useTransition } from "react";
import { X } from "lucide-react";
import { toast } from "sonner";
// Импорт из конкретного файла, не из барреля entities/task: тот
// реэкспортирует server-only api (см. TaskForm.tsx).
import {
  MAX_TAGS,
  MAX_TAG_LEN,
  TIER_OPTIONS,
  normalizeTag,
  tierValue,
  type Task,
  type TierValue,
} from "@/entities/task/model/types";
import { saveTaskShowcase } from "../api/manage-task";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { Label } from "@/shared/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/shared/ui/select";

function parseTier(v: TierValue): { kyu_tier: number | null; dan_tier: number | null } {
  const [kind, n] = v.split(":");
  return kind === "kyu" ? { kyu_tier: Number(n), dan_tier: null } : { kyu_tier: null, dan_tier: Number(n) };
}

function sameTags(a: string[], b: string[]) {
  return a.length === b.length && a.every((t, i) => t === b[i]);
}

// TAG_RE — разрешённые символы тега, как у сервера (tasksdomain.tagRe);
// правило держит сервер, здесь — чтобы сказать об ошибке сразу, до сохранения.
const TAG_RE = /^[\p{L}\p{N}][\p{L}\p{N}+#.-]*$/u;

// TaskShowcaseForm — тир (кю/дан) и теги задачи: по ним каталог миссий
// фильтрует и считает "твой уровень". Не часть содержимого задачи — свои
// эндпоинты, своя кнопка сохранения; правка не снимает проверку и не
// обнуляет контрольные прогоны. Кнопка outline: ember на экране задачи уже
// занят сохранением самой задачи (один CTA на экран, см. CLAUDE.md).
export function TaskShowcaseForm({ task, onSaved }: { task: Task; onSaved?: (t: Task) => void }) {
  const [saved, setSaved] = useState(task);
  const [tier, setTier] = useState<TierValue | null>(tierValue(task));
  const [tags, setTags] = useState<string[]>(task.tags ?? []);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<string | undefined>(undefined);
  const [pending, startTransition] = useTransition();

  const savedTier = tierValue(saved);
  const savedTags = saved.tags ?? [];
  const tierChanged = tier !== null && tier !== savedTier;
  const tagsChanged = !sameTags(tags, savedTags);

  // addDraft — забирает набранное в чипы; запятая внутри строки делит на
  // несколько тегов сразу (вставка "строки, сети" из буфера).
  function addDraft() {
    const next = [...tags];
    for (const part of draft.split(",")) {
      const tag = normalizeTag(part);
      if (!tag || next.includes(tag)) continue;
      if (tag.length > MAX_TAG_LEN) {
        setError(`тег «${tag}» длиннее ${MAX_TAG_LEN} символов`);
        return;
      }
      if (!TAG_RE.test(tag)) {
        setError(`тег «${tag}»: только буквы, цифры, дефис и знаки + # . — начинается с буквы или цифры`);
        return;
      }
      if (next.length >= MAX_TAGS) {
        setError(`у задачи не больше ${MAX_TAGS} тегов`);
        return;
      }
      next.push(tag);
    }
    setError(undefined);
    setTags(next);
    setDraft("");
  }

  function handleKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      addDraft();
    } else if (e.key === "Backspace" && draft === "" && tags.length > 0) {
      setTags(tags.slice(0, -1));
    }
  }

  function handleSave() {
    setError(undefined);
    startTransition(async () => {
      const result = await saveTaskShowcase(saved, tierChanged ? parseTier(tier!) : null, tagsChanged ? tags : null);
      if (result.error) {
        setError(result.error);
        toast.error(result.error);
        return;
      }
      const t = result.task!;
      setSaved(t);
      setTier(tierValue(t));
      setTags(t.tags ?? []);
      onSaved?.(t);
      toast.success("Тир и теги сохранены");
    });
  }

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-col gap-1 text-sm">
        <Label htmlFor={`task-tier-${task.id}`}>Тир</Label>
        {/* "" — не undefined: иначе Select переключится из неуправляемого в
            управляемый при первом выборе у задачи без тира. */}
        <Select value={tier ?? ""} onValueChange={(v) => setTier(v as TierValue)}>
          <SelectTrigger id={`task-tier-${task.id}`} className="w-full font-mono sm:w-48">
            <SelectValue placeholder="не задан" />
          </SelectTrigger>
          <SelectContent>
            {TIER_OPTIONS.map((o) => (
              <SelectItem key={o.value} value={o.value} className="font-mono">
                {o.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <p className="text-xs text-muted-foreground">
          Ступень на лестнице ранга: кю от 10 к 1, дальше дан от 1 к 7. На очки не влияет — только на то, кому
          задача считается «по уровню».
        </p>
      </div>

      <div className="flex flex-col gap-1 text-sm">
        <Label htmlFor={`task-tags-${task.id}`}>Теги</Label>
        <div className="flex min-h-10 flex-wrap items-center gap-1.5 rounded-md border px-2 py-1.5 focus-within:border-brand">
          {tags.map((tag) => (
            <Badge key={tag} variant="outline" className="gap-1 pr-1 text-[11.5px]">
              #{tag}
              <button
                type="button"
                onClick={() => setTags(tags.filter((t) => t !== tag))}
                className="text-muted-foreground hover:text-foreground"
                aria-label={`убрать тег ${tag}`}
              >
                <X className="size-3" />
              </button>
            </Badge>
          ))}
          <Input
            id={`task-tags-${task.id}`}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={handleKeyDown}
            onBlur={() => draft.trim() && addDraft()}
            placeholder={tags.length === 0 ? "строки, сети…" : ""}
            disabled={tags.length >= MAX_TAGS}
            className="h-7 min-w-32 flex-1 border-0 px-1 font-mono text-[12.5px] focus:border-0 kbd:ring-0"
          />
        </div>
        <p className="text-xs text-muted-foreground">
          Enter или запятая добавляют тег. Буквы, цифры, дефис и + # . (c++, node.js). По тегам фильтруется
          каталог миссий; до {MAX_TAGS} штук.
        </p>
      </div>

      <Button
        type="button"
        variant="outline"
        className="self-start"
        disabled={pending || (!tierChanged && !tagsChanged)}
        onClick={handleSave}
      >
        {pending ? "Сохраняем…" : "Сохранить тир и теги"}
      </Button>
      {error && <p className="text-sm text-destructive">{error}</p>}
    </div>
  );
}
