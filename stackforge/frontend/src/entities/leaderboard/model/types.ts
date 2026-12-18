export interface LeaderboardEntry {
  rank: number;
  user_id: number;
  progress: number;
  nickname: string;
  display_name: string;
}

export type LeaderboardScope = "all" | "group";

export interface DuelsLeaderboardEntry {
  place: number;
  user_id: number;
  nickname: string;
  // dan — только если рейтинг уже выше первого дана (см. backend,
  // rankdomain.DanForRating) — ниже кю рядом с Эло не показываем.
  dan?: number;
  dan_virtue?: string;
  elo: number;
  wins: number;
  losses: number;
  is_me: boolean;
  // movement — сдвиг места по лестнице Эло за неделю (положительное —
  // поднялся); нет поля — участника не было в недельном снимке.
  movement?: number;
}

export interface DuelsLeaderboard {
  items: DuelsLeaderboardEntry[];
  total: number;
  // me — null, если пользователь ещё не сыграл ни одной рейтинговой дуэли.
  me: DuelsLeaderboardEntry | null;
}

export interface DojoLeaderboardEntry {
  place: number;
  user_id: number;
  nickname: string;
  kyu: number;
  kyu_virtue: string;
  points: number;
  solved: number;
  is_me: boolean;
  // movement — сдвиг места за неделю (положительное — поднялся); нет поля —
  // участника не было в недельном снимке.
  movement?: number;
}

export interface DojoLeaderboard {
  items: DojoLeaderboardEntry[];
  total: number;
  // me — null, если пользователь ещё не решил ни одной задачи.
  me: DojoLeaderboardEntry | null;
}
