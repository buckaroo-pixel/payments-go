import {
  branchLabel,
  CATALOG_LEVELS,
  CATALOG_SORTS,
  CATALOG_STATUSES,
  CATALOG_TIERS,
  DIFFICULTIES,
  difficultyLabel,
  MAX_TAGS,
  normalizeTag,
  type CatalogFilter,
  type CatalogSort,
  type Difficulty,
} from "./types";

// Адрес каталога миссий: фильтр и порядок живут в URL, первую страницу под
// них рисует сервер. Здесь — только перевод адреса в фильтр и обратно;
// отбор, порядок и счётчики считает core-api (GET /tasks).

// MAX_CATALOG_QUERY — тот же предел, что у backend maxCatalogQuery.
export const MAX_CATALOG_QUERY = 100;

type SearchParams = Record<string, string | string[] | undefined>;

// list — значения параметра списком: и через запятую, и повтором.
function list(value: string | string[] | undefined): string[] {
  const values = Array.isArray(value) ? value : value ? [value] : [];
  return values
    .flatMap((v) => v.split(","))
    .map((v) => v.trim())
    .filter(Boolean);
}

function first(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}

// normalizeQuery — поиск как его примет сервер: без пробелов по краям и не
// длиннее MAX_CATALOG_QUERY.
export function normalizeQuery(raw: string): string {
  return raw.trim().slice(0, MAX_CATALOG_QUERY).trim();
}

// parseCatalogParams — фильтр и порядок из адреса /missions. Незнакомые
// значения молча отбрасываются (адрес мог набрать человек), чтобы сервер
// не ответил 400 на всю страницу; старый ?tag= (один тег) читается как
// ?tags=. По умолчанию — весь каталог «по твоему уровню».
export function parseCatalogParams(sp: SearchParams): { filter: CatalogFilter; sort: CatalogSort } {
  const filter: CatalogFilter = {};
  const q = normalizeQuery(first(sp.q) ?? "");
  if (q) filter.q = q;
  const branch = first(sp.branch);
  if (branch === "code_judge" || branch === "ssh_sandbox") filter.branch = branch;
  const tags = [...new Set([...list(sp.tags), ...list(sp.tag)].map(normalizeTag).filter(Boolean))].slice(0, MAX_TAGS);
  if (tags.length > 0) filter.tags = tags;
  const difficulty = DIFFICULTIES.filter((d) => list(sp.difficulty).includes(d));
  if (difficulty.length > 0) filter.difficulty = difficulty;
  const status = CATALOG_STATUSES.find((s) => s.key === first(sp.status))?.key;
  if (status) filter.status = status;
  const level = CATALOG_LEVELS.find((l) => l.key === first(sp.level))?.key;
  const tier = CATALOG_TIERS.find((t) => t.key === first(sp.tier))?.key;
  if (level) filter.level = level;
  else if (tier) filter.tier = tier;
  const sort = CATALOG_SORTS.find((s) => s.key === first(sp.sort))?.key ?? "level";
  return { filter, sort };
}

// catalogQuery — параметры GET /tasks (и адреса /missions) без пустых
// значений; порядок сложностей — как в DIFFICULTIES, чтобы один и тот же
// фильтр давал один и тот же адрес.
export function catalogQuery(filter: CatalogFilter, sort?: CatalogSort): Record<string, string | undefined> {
  return {
    q: filter.q || undefined,
    branch: filter.branch,
    tags: filter.tags?.length ? filter.tags.join(",") : undefined,
    difficulty: filter.difficulty?.length ? DIFFICULTIES.filter((d) => filter.difficulty?.includes(d)).join(",") : undefined,
    status: filter.status,
    level: filter.level,
    tier: filter.level ? undefined : filter.tier,
    sort,
  };
}

// catalogHref — адрес /missions под фильтр и порядок. «По твоему уровню» —
// порядок по умолчанию, в адрес не пишется.
export function catalogHref(filter: CatalogFilter, sort: CatalogSort): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(catalogQuery(filter, sort === "level" ? undefined : sort))) {
    if (value) params.set(key, value);
  }
  const query = params.toString();
  return query ? `/missions?${query}` : "/missions";
}

// activeFilterCount — сколько групп фильтра задано (поиск, ветка, теги,
// сложность, состояние, уровень) — число на кнопке «Фильтры (N)».
export function activeFilterCount(filter: CatalogFilter): number {
  return [
    filter.q,
    filter.branch,
    filter.tags?.length,
    filter.difficulty?.length,
    filter.status,
    filter.level ?? filter.tier,
  ].filter(Boolean).length;
}

// describeFilter — заданные фильтры словами, для пустого состояния: «поиск
// «ёж», ветка DevOps, теги #a #b, сложность: простая, средняя, начатые».
export function describeFilter(filter: CatalogFilter): string {
  const parts: string[] = [];
  if (filter.q) parts.push(`поиск «${filter.q}»`);
  if (filter.branch) parts.push(`ветка ${branchLabel[filter.branch]}`);
  if (filter.tags?.length) parts.push(`${filter.tags.length === 1 ? "тег" : "теги"} ${filter.tags.map((t) => `#${t}`).join(" ")}`);
  if (filter.difficulty?.length) {
    parts.push(`сложность: ${filter.difficulty.map((d: Difficulty) => difficultyLabel[d]).join(", ")}`);
  }
  if (filter.status) parts.push(CATALOG_STATUSES.find((s) => s.key === filter.status)!.label.toLowerCase());
  if (filter.level) parts.push(CATALOG_LEVELS.find((l) => l.key === filter.level)!.label.toLowerCase());
  else if (filter.tier) parts.push(`тир ${CATALOG_TIERS.find((t) => t.key === filter.tier)!.label}`);
  return parts.join(", ");
}
