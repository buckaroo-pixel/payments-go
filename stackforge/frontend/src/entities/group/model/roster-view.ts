import type { GroupRosterEntry } from "./types";

// Вид ростера потока: отбор по состоянию, поиск по нику и порядок. Считается
// на сервере Next (экран — серверный компонент) из уже полученного ростера:
// сам ростер приходит целиком и в порядке «кому нужен учитель», отдельный
// запрос под каждый вид не нужен.

export const ROSTER_STATUSES = ["attention", "stuck_test", "inactive", "ok"] as const;
export type RosterStatus = (typeof ROSTER_STATUSES)[number];

export const rosterStatusLabel: Record<RosterStatus, string> = {
  attention: "требуют внимания",
  stuck_test: "застряли на тесте",
  inactive: "не заходили",
  ok: "идут по плану",
};

export const ROSTER_SORTS = ["need", "progress_asc", "progress_desc", "solved", "nickname"] as const;
export type RosterSort = (typeof ROSTER_SORTS)[number];

export const rosterSortLabel: Record<RosterSort, string> = {
  need: "кому нужна помощь",
  progress_asc: "прогресс: меньше",
  progress_desc: "прогресс: больше",
  solved: "больше задач сдано",
  nickname: "по нику",
};

export interface RosterView {
  q: string;
  status: RosterStatus | "";
  sort: RosterSort;
}

/** Разбор параметров адреса: неизвестное значение молча сбрасывается в умолчание. */
export function parseRosterView(p: { q?: unknown; status?: unknown; sort?: unknown }): RosterView {
  const str = (v: unknown) => (typeof v === "string" ? v : "");
  const status = str(p.status);
  const sort = str(p.sort);
  return {
    q: str(p.q).trim().slice(0, 64),
    status: (ROSTER_STATUSES as readonly string[]).includes(status) ? (status as RosterStatus) : "",
    sort: (ROSTER_SORTS as readonly string[]).includes(sort) ? (sort as RosterSort) : "need",
  };
}

function matchesStatus(e: GroupRosterEntry, status: RosterStatus): boolean {
  switch (status) {
    case "attention":
      return e.attention != null;
    case "stuck_test":
      return e.attention?.type === "stuck_test";
    case "inactive":
      return e.attention?.type === "inactive";
    case "ok":
      return e.attention == null;
  }
}

/** Отбор и порядок ростера; `need` оставляет серверный порядок как есть. */
export function applyRosterView(roster: GroupRosterEntry[], v: RosterView): GroupRosterEntry[] {
  const q = v.q.toLowerCase();
  const out = roster.filter(
    (e) => (v.status === "" || matchesStatus(e, v.status)) && (q === "" || e.nickname.toLowerCase().includes(q)),
  );
  const byNick = (a: GroupRosterEntry, b: GroupRosterEntry) => a.nickname.localeCompare(b.nickname, "ru");
  switch (v.sort) {
    case "progress_asc":
      return out.sort((a, b) => a.progress_pct - b.progress_pct || byNick(a, b));
    case "progress_desc":
      return out.sort((a, b) => b.progress_pct - a.progress_pct || byNick(a, b));
    case "solved":
      return out.sort((a, b) => b.solved_count - a.solved_count || byNick(a, b));
    case "nickname":
      return out.sort(byNick);
    default:
      return out;
  }
}
