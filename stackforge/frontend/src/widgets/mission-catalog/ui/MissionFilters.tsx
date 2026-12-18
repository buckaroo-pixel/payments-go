"use client";

import { useEffect, useRef, useState } from "react";
import { ArrowDownUp, Search, SlidersHorizontal, X } from "lucide-react";
// Прямые импорты из model/, не из барреля @/entities/task — тот тянет
// server-only API (см. MissionCatalog).
import {
  branchLabel,
  CATALOG_LEVELS,
  CATALOG_SORTS,
  CATALOG_STATUSES,
  CATALOG_TIERS,
  DIFFICULTIES,
  difficultyLabel,
  type CatalogFilter,
  type CatalogLevel,
  type CatalogSort,
  type CatalogStatus,
  type CatalogTag,
  type CatalogTier,
  type Difficulty,
  type TaskType,
} from "@/entities/task/model/types";
import { activeFilterCount, MAX_CATALOG_QUERY, normalizeQuery } from "@/entities/task/model/catalog";
import { cn } from "cn";
import { Eyebrow } from "@/shared/ui/kit";
import { Button } from "@/shared/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/shared/ui/dropdown-menu";
import { Input } from "@/shared/ui/input";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/shared/ui/select";
import { Popover, PopoverContent, PopoverTrigger } from "@/shared/ui/popover";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/shared/ui/tooltip";
import { ToggleGroup, ToggleGroupItem } from "@/shared/ui/toggle-group";

// Задержка перед поиском: запрос уходит, когда человек перестал печатать.
const SEARCH_DEBOUNCE_MS = 300;

// Значение «без фильтра» у переключателей и списков.
const ALL = "all";

const CHIP =
  "h-9 rounded-md border px-3 font-mono text-[12px] data-[state=on]:border-brand data-[state=on]:bg-brand data-[state=on]:text-background";

// allTags — все теги (частые первыми, порядок серверный) и выбранные,
// которых в списке нет (тег другой ветки из старой ссылки).
function allTags(tags: CatalogTag[], selected: string[]): string[] {
  const names = tags.map((t) => t.tag);
  return [...names, ...selected.filter((t) => !names.includes(t))];
}

// levelValue — одно значение списка «Уровень»: мой, на вырост или точный тир.
function levelValue(filter: CatalogFilter): string {
  return filter.level ?? filter.tier ?? ALL;
}

function withLevel(filter: CatalogFilter, value: string): CatalogFilter {
  const next: CatalogFilter = { ...filter, level: undefined, tier: undefined };
  if (CATALOG_LEVELS.some((l) => l.key === value)) next.level = value as CatalogLevel;
  else if (CATALOG_TIERS.some((t) => t.key === value)) next.tier = value as CatalogTier;
  return next;
}

// MissionFilters — строка каталога: поиск (название или тег) и две иконки —
// «Фильтры» (попап со всеми фильтрами, на иконке — сколько включено) и
// «Сортировка» (попап с порядками). Каждое изменение — сразу новый адрес
// (onChange/onSortChange), поиск — после паузы в наборе. Сам ничего не
// отбирает и не считает: список и счётчик приходят с сервера.
export function MissionFilters({
  filter,
  tags,
  onChange,
  sort,
  onSortChange,
}: {
  filter: CatalogFilter;
  tags: CatalogTag[];
  onChange: (next: CatalogFilter) => void;
  sort: CatalogSort;
  onSortChange: (next: CatalogSort) => void;
}) {
  const count = activeFilterCount(filter);
  const hasTags = tags.length > 0 || (filter.tags?.length ?? 0) > 0;
  const sortLabel = CATALOG_SORTS.find((s) => s.key === sort)?.label ?? "";

  return (
    <div className="flex items-center gap-1.5">
      <SearchInput filter={filter} onChange={onChange} />
      <Popover>
        <Tooltip>
          <TooltipTrigger asChild>
            <PopoverTrigger asChild>
              <Button
                variant="outline"
                size="icon"
                aria-label={count > 0 ? `Фильтры: включено ${count}` : "Фильтры"}
                className={cn("relative size-9 shrink-0", count > 0 && "border-brand text-brand")}
              >
                <SlidersHorizontal className="size-4" />
                {count > 0 && (
                  <span className="absolute -top-1.5 -right-1.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-brand px-1 font-mono text-[10px] leading-none text-background">
                    {count}
                  </span>
                )}
              </Button>
            </PopoverTrigger>
          </TooltipTrigger>
          <TooltipContent>Фильтры</TooltipContent>
        </Tooltip>
        <PopoverContent align="end" className="flex max-h-[min(70vh,560px)] w-[min(360px,calc(100vw-32px))] flex-col gap-4 overflow-y-auto">
          <Section title="Ветка">
            <BranchSwitch value={filter.branch} onChange={(branch) => onChange({ ...filter, branch })} />
          </Section>
          <Section title="Сложность">
            <DifficultyToggles value={filter.difficulty ?? []} onChange={(difficulty) => onChange({ ...filter, difficulty })} />
          </Section>
          <Section title="Состояние">
            <StatusSwitch value={filter.status} onChange={(status) => onChange({ ...filter, status })} />
          </Section>
          <Section title="Уровень">
            <LevelSelect value={levelValue(filter)} onChange={(v) => onChange(withLevel(filter, v))} />
          </Section>
          {hasTags && (
            <Section title="Теги — все выбранные сразу">
              <TagChips
                names={allTags(tags, filter.tags ?? [])}
                counts={tags}
                value={filter.tags ?? []}
                onChange={(next) => onChange({ ...filter, tags: next })}
              />
            </Section>
          )}
          {count > 0 && (
            <Button variant="outline" size="sm" className="self-start" onClick={() => onChange({})}>
              Сбросить фильтры ({count})
            </Button>
          )}
        </PopoverContent>
      </Popover>
      <DropdownMenu>
        <Tooltip>
          <TooltipTrigger asChild>
            <DropdownMenuTrigger asChild>
              <Button variant="outline" size="icon" aria-label={`Сортировка: ${sortLabel}`} className="size-9 shrink-0">
                <ArrowDownUp className="size-4" />
              </Button>
            </DropdownMenuTrigger>
          </TooltipTrigger>
          <TooltipContent>Сортировка: {sortLabel}</TooltipContent>
        </Tooltip>
        <DropdownMenuContent align="end" className="min-w-48">
          <DropdownMenuLabel className="font-mono text-[10.5px] font-bold uppercase tracking-[0.12em] text-muted-foreground">
            Сортировка
          </DropdownMenuLabel>
          <DropdownMenuRadioGroup value={sort} onValueChange={(v) => v !== sort && onSortChange(v as CatalogSort)}>
            {CATALOG_SORTS.map((s) => (
              <DropdownMenuRadioItem key={s.key} value={s.key}>
                {s.label}
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <div className="flex flex-col gap-2">
      <Eyebrow>{title}</Eyebrow>
      {children}
    </div>
  );
}

// SearchInput — поиск по названию или тегу. Набранное живёт локально и уходит в
// адрес через SEARCH_DEBOUNCE_MS после последней клавиши; адрес, сменённый
// снаружи («Сбросить фильтры», «назад»), переписывает поле — но не то, что
// человек ещё печатает поверх уже отправленного.
function SearchInput({ filter, onChange }: { filter: CatalogFilter; onChange: (next: CatalogFilter) => void }) {
  const propQuery = filter.q ?? "";
  const [query, setQuery] = useState(propQuery);
  const [sent, setSent] = useState(propQuery);
  const [prevProp, setPrevProp] = useState(propQuery);
  if (propQuery !== prevProp) {
    setPrevProp(propQuery);
    if (propQuery !== sent) {
      setSent(propQuery);
      setQuery(propQuery);
    }
  }

  // Таймер и свежие filter/onChange для отложенного вызова: к моменту
  // срабатывания человек мог поменять другой фильтр.
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const latest = useRef({ filter, onChange });
  useEffect(() => {
    latest.current = { filter, onChange };
  });
  useEffect(() => () => clearTimeout(timer.current), []);

  function submit(value: string, delay: number) {
    clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      const q = normalizeQuery(value);
      const current = latest.current.filter;
      if (q === (current.q ?? "")) return;
      setSent(q);
      latest.current.onChange({ ...current, q: q || undefined });
    }, delay);
  }

  return (
    <div className="relative min-w-0 flex-1 sm:max-w-md">
      <Search className="pointer-events-none absolute left-3 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
      <Input
        value={query}
        maxLength={MAX_CATALOG_QUERY}
        onChange={(e) => {
          setQuery(e.target.value);
          submit(e.target.value, SEARCH_DEBOUNCE_MS);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") submit(query, 0);
        }}
        placeholder="Название или #тег"
        aria-label="Поиск по названию или тегу"
        enterKeyHint="search"
        className="h-9 pl-8 pr-8 text-[13px] md:text-[13px]"
      />
      {query !== "" && (
        <button
          type="button"
          onClick={() => {
            setQuery("");
            submit("", 0);
          }}
          className="absolute right-2 top-1/2 flex size-5 -translate-y-1/2 items-center justify-center text-muted-foreground hover:text-foreground"
          aria-label="Очистить поиск"
        >
          <X className="size-3.5" />
        </button>
      )}
    </div>
  );
}

// BranchSwitch — ветка: все, программирование или DevOps (одна из трёх).
function BranchSwitch({ value, onChange }: { value?: TaskType; onChange: (next?: TaskType) => void }) {
  return (
    <ToggleGroup
      type="single"
      value={value ?? ALL}
      onValueChange={(v) => v && v !== (value ?? ALL) && onChange(v === ALL ? undefined : (v as TaskType))}
      className="flex-wrap justify-start gap-1.5"
      aria-label="Ветка"
    >
      {[
        { value: ALL, label: "Все" },
        { value: "code_judge", label: branchLabel.code_judge },
        { value: "ssh_sandbox", label: branchLabel.ssh_sandbox },
      ].map((b) => (
        <ToggleGroupItem key={b.value} value={b.value} className={CHIP}>
          {b.label}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

// DifficultyToggles — сложность, любые из четырёх (пусто — все).
function DifficultyToggles({ value, onChange }: { value: Difficulty[]; onChange: (next?: Difficulty[]) => void }) {
  return (
    <ToggleGroup
      type="multiple"
      value={value}
      onValueChange={(v) => onChange(v.length > 0 ? (v as Difficulty[]) : undefined)}
      className="flex-wrap justify-start gap-1.5"
      aria-label="Сложность"
    >
      {DIFFICULTIES.map((d) => (
        <ToggleGroupItem key={d} value={d} className={CHIP}>
          {difficultyLabel[d]}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

// StatusSwitch — состояние: все, не решённые, начатые или решённые.
function StatusSwitch({ value, onChange }: { value?: CatalogStatus; onChange: (next?: CatalogStatus) => void }) {
  return (
    <ToggleGroup
      type="single"
      value={value ?? ALL}
      onValueChange={(v) => v && v !== (value ?? ALL) && onChange(v === ALL ? undefined : (v as CatalogStatus))}
      className="flex-wrap justify-start gap-1.5"
      aria-label="Состояние"
    >
      {[{ key: ALL, label: "Все" }, ...CATALOG_STATUSES].map((s) => (
        <ToggleGroupItem key={s.key} value={s.key} className={CHIP}>
          {s.label}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}

// LevelSelect — «мой уровень», «на вырост» или конкретный кю/дан.
function LevelSelect({ value, onChange }: { value: string; onChange: (next: string) => void }) {
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger className={cn("h-9 w-full font-mono text-[12px]", value !== ALL && "border-brand text-brand")} aria-label="Уровень">
        <SelectValue />
      </SelectTrigger>
      <SelectContent className="max-h-80">
        <SelectItem value={ALL} className="font-mono text-[12px]">
          Все уровни
        </SelectItem>
        {CATALOG_LEVELS.map((l) => (
          <SelectItem key={l.key} value={l.key} className="font-mono text-[12px]">
            {l.label}
          </SelectItem>
        ))}
        <SelectSeparator />
        <SelectGroup>
          <SelectLabel className="font-mono text-[10.5px] uppercase tracking-[0.12em]">Тир</SelectLabel>
          {CATALOG_TIERS.map((t) => (
            <SelectItem key={t.key} value={t.key} className="font-mono text-[12px]">
              {t.label}
            </SelectItem>
          ))}
        </SelectGroup>
      </SelectContent>
    </Select>
  );
}

// TagChips — теги чипами, выбор нескольких: задача должна нести все.
function TagChips({
  names,
  counts,
  value,
  onChange,
}: {
  names: string[];
  counts: CatalogTag[];
  value: string[];
  onChange: (next?: string[]) => void;
}) {
  return (
    <ToggleGroup
      type="multiple"
      value={value}
      onValueChange={(v) => onChange(v.length > 0 ? v : undefined)}
      className="flex-wrap justify-start gap-1.5"
      aria-label="Теги"
    >
      {names.map((t) => {
        const n = counts.find((c) => c.tag === t)?.count;
        return (
          <ToggleGroupItem key={t} value={t} className={cn(CHIP, "gap-1.5")}>
            #{t}
            {n != null && <span className="opacity-60">{n}</span>}
          </ToggleGroupItem>
        );
      })}
    </ToggleGroup>
  );
}
