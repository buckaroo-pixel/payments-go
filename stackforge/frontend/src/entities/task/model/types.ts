export type CheckMode = "auto" | "manual";
export type Difficulty = "easy" | "medium" | "hard" | "expert";
export type TaskType = "code_judge" | "ssh_sandbox";

export const difficultyLabel: Record<Difficulty, string> = {
  easy: "простая",
  medium: "средняя",
  hard: "сложная",
  expert: "экспертная",
};

export const taskTypeLabel: Record<TaskType, string> = {
  code_judge: "программирование",
  ssh_sandbox: "DevOps",
};

// branchLabel — та же ось (tasks.Type), но как имя ветки додзё, не тип
// задачи в бейдже: с заглавной (см. CLAUDE.md, "Доменная модель"). Ветка —
// представление, не отдельное поле на бэкенде.
export const branchLabel: Record<TaskType, string> = {
  code_judge: "Программирование",
  ssh_sandbox: "DevOps",
};

export interface Task {
  id: number;
  // course_id — отсутствует у миссии додзё вне курса.
  course_id?: number;
  type: TaskType;
  // lesson_id — задача как практика конкретного урока (см. entities/lesson).
  lesson_id?: number;
  slug: string;
  title: string;
  description: string;
  difficulty: Difficulty;
  language_id?: number;
  cpu_time_limit?: number;
  check_mode?: CheckMode;
  checker_script?: string;
  diagnostic_script?: string;
  sandbox_ttl_minutes?: number;
  // kyu_tier/dan_tier — витринный тир на лестнице ранга (см.
  // backend/core-api/internal/modules/tasks/domain/task.go), НЕ влияет на
  // очки додзё — только на то, что считается "твоим уровнем" (см.
  // shared/lib/rank, availableForRank). Ровно одно из двух непусто.
  kyu_tier?: number;
  dan_tier?: number;
  tags?: string[];
  // solved_count/success_rate_pct — витрина каталога (сколько человек
  // решило, процент проходимости сабмитов); state — состояние ДЛЯ ТЕКУЩЕГО
  // пользователя. Все три — только в композитном GET /tasks
  // (см. backend, handleListMissions), не в одиночном GET /tasks/{id}.
  solved_count?: number;
  success_rate_pct?: number;
  state?: "solved" | "attempted" | "new";
  // available/level_distance — "твой уровень" (см. shared/lib/rank на
  // бэкенде, rankdomain.Available/LevelDistance) — посчитаны сервером, не
  // фронтом: предикат живёт в одном месте, иначе он неизбежно разойдётся с
  // бэкендом на первой же правке правила. Тоже только в GET /tasks.
  available?: boolean;
  level_distance?: number;
  // verified/requires_verification — см. Волна 2, Блок 4: задача не
  // отдаётся студентам, пока не сошлись три контрольных прогона.
  // requires_verification=false (check_mode=manual) — verified всегда true.
  verified: boolean;
  requires_verification: boolean;
  // reaction — оценки задачи для текущего пользователя, только в одиночном
  // GET /tasks/{id}. Числа «не нравится» сервер не отдаёт намеренно.
  reaction?: TaskReaction;
  created_at: string;
  updated_at: string;
}

export type ReactionValue = "like" | "dislike";

export interface TaskReaction {
  like_count: number;
  my_reaction: ReactionValue | null;
}

// SimilarTask — строка блока «Похожие» (GET /tasks/{id}/similar): порядок
// серверный, state — для текущего пользователя.
export interface SimilarTask {
  id: number;
  course_id?: number;
  title: string;
  difficulty: Difficulty;
  kyu_tier?: number;
  dan_tier?: number;
  tags: string[];
  state: "solved" | "attempted" | "new";
}

// tierLabel — витринный тир задачи ("5 кю", "2 дан"); null, если тир не
// задан (у задач, заведённых до появления тиров).
export function tierLabel(t: Pick<Task, "kyu_tier" | "dan_tier">): string | null {
  if (t.kyu_tier != null) return `${t.kyu_tier} кю`;
  if (t.dan_tier != null) return `${t.dan_tier} дан`;
  return null;
}

// TierValue — тир одной строкой для Select ("kyu:5", "dan:2"): кю и дан
// взаимоисключающи и ровно один обязателен (см. backend,
// tasksdomain.Task.SetTier), поэтому это один выбор, а не два поля.
export type TierValue = `kyu:${number}` | `dan:${number}`;

// TIER_OPTIONS — лестница в порядке роста сложности: кю 10→1, затем дан 1→7
// (та же шкала, что у ранга, см. backend rankdomain).
export const TIER_OPTIONS: { value: TierValue; label: string }[] = [
  ...Array.from({ length: 10 }, (_, i) => 10 - i).map((k) => ({ value: `kyu:${k}` as TierValue, label: `${k} кю` })),
  ...Array.from({ length: 7 }, (_, i) => i + 1).map((d) => ({ value: `dan:${d}` as TierValue, label: `${d} дан` })),
];

export function tierValue(t: Pick<Task, "kyu_tier" | "dan_tier">): TierValue | null {
  if (t.kyu_tier != null) return `kyu:${t.kyu_tier}`;
  if (t.dan_tier != null) return `dan:${t.dan_tier}`;
  return null;
}

// MAX_TAGS/MAX_TAG_LEN — те же пределы, что у backend tasksdomain.MaxTags/
// MaxTagLen; сервер проверяет их сам, здесь — чтобы не дать набрать заведомо
// отклоняемое.
export const MAX_TAGS = 10;
export const MAX_TAG_LEN = 32;

// normalizeTag — то же приведение, что у backend tasksdomain.NormalizeTags
// (обрезка, без ведущей "#", нижний регистр, пробелы → дефис), только чтобы
// чип сразу выглядел так, как сохранится. Источник истины — ответ сервера:
// после сохранения форма берёт набор тегов из него.
export function normalizeTag(raw: string): string {
  return raw
    .trim()
    .replace(/^#+/, "")
    .trim()
    .split(/\s+/)
    .filter(Boolean)
    .join("-")
    .toLowerCase();
}

export interface TestCase {
  id: number;
  task_id: number;
  input: string;
  expected_output: string;
  hidden: boolean;
}

// CatalogSort — порядок каталога миссий; считает сервер (GET /tasks?sort=),
// фронт рисует строки в пришедшем порядке.
export type CatalogSort = "level" | "easy" | "hard" | "fresh" | "rate" | "popular" | "points" | "title";

export const CATALOG_SORTS: { key: CatalogSort; label: string }[] = [
  { key: "level", label: "по твоему уровню" },
  { key: "easy", label: "сначала лёгкие" },
  { key: "hard", label: "сначала сложные" },
  { key: "fresh", label: "сначала свежие" },
  { key: "rate", label: "по проценту сдач" },
  { key: "popular", label: "популярные" },
  { key: "points", label: "больше очков" },
  { key: "title", label: "по названию" },
];

// CatalogStatus — состояние задачи для зрителя (?status=): «не решённые»
// включают начатые. Наборы считает сервер по сдачам зрителя.
export type CatalogStatus = "unsolved" | "attempted" | "solved";

export const CATALOG_STATUSES: { key: CatalogStatus; label: string }[] = [
  { key: "unsolved", label: "Не решённые" },
  { key: "attempted", label: "Начатые" },
  { key: "solved", label: "Решённые" },
];

// CatalogLevel — уровень (?level=): «мой» — доступные зрителю тиры, «на
// вырост» — ровно ступень выше; правило — на сервере (rankdomain).
export type CatalogLevel = "mine" | "stretch";

export const CATALOG_LEVELS: { key: CatalogLevel; label: string }[] = [
  { key: "mine", label: "Мой уровень" },
  { key: "stretch", label: "На вырост" },
];

// CatalogTier — точный тир (?tier=): k1–k10 или d1–d7.
export type CatalogTier = `k${number}` | `d${number}`;

// CATALOG_TIERS — тиры для фильтра в порядке роста сложности, как
// TIER_OPTIONS: кю 10→1, затем дан 1→7.
export const CATALOG_TIERS: { key: CatalogTier; label: string }[] = [
  ...Array.from({ length: 10 }, (_, i) => 10 - i).map((k) => ({ key: `k${k}` as CatalogTier, label: `${k} кю` })),
  ...Array.from({ length: 7 }, (_, i) => i + 1).map((d) => ({ key: `d${d}` as CatalogTier, label: `${d} дан` })),
];

export const DIFFICULTIES: Difficulty[] = ["easy", "medium", "hard", "expert"];

// CatalogFilter — фильтр каталога: все поля складываются через И, пустое
// поле не фильтрует. level и tier взаимоисключающи.
export interface CatalogFilter {
  q?: string;
  branch?: TaskType;
  // tags — у задачи должны быть все выбранные теги.
  tags?: string[];
  difficulty?: Difficulty[];
  status?: CatalogStatus;
  level?: CatalogLevel;
  tier?: CatalogTier;
}

// CatalogTag — чип фильтра: тег и число миссий с ним. Порядок (частые
// первыми) — серверный.
export interface CatalogTag {
  tag: string;
  count: number;
}

// MissionsPage — страница каталога (GET /tasks). unverified_count — только
// преподавателю и админу: сколько миссий под фильтром не видно студентам.
export interface MissionsPage {
  items: Task[];
  limit: number;
  next_cursor?: string;
  total_count: number;
  unverified_count?: number;
}
